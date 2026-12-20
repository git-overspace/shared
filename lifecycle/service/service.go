package service

import (
	"context"
	"errors"
	"reflect"
	"sync"

	"git.overspace/lifecycle"
)

type service[T lifecycle.Closable] struct {
	factory lifecycle.InstanceFactory[T]
	// mu защищает состояние, текущий запуск и очередь уведомлений.
	mu      sync.Mutex
	state   lifecycle.State
	current *execution[T]

	handlers     [3][]func(T)
	lastCallback <-chan struct{}
}

type execution[T lifecycle.Closable] struct {
	instance T
	// result сообщает исход работы компонента. ready означает, что фабрика вернулась.
	result chan error
	ready  chan struct{}
	// shutdownDone просит наблюдателя выйти, watchDone подтверждает его выход.
	// stopped закрывается позже, когда сервис можно запускать снова.
	shutdownDone chan struct{}
	watchDone    chan struct{}
	stopped      chan struct{}
	stopStarted  bool
	stopErr      error
	abortDone    chan struct{}
	abortErr     error
}

// New создаёт сервис с заданной функцией запуска экземпляра.
func New[T lifecycle.Closable](factory lifecycle.InstanceFactory[T]) lifecycle.Service[T] {
	return &service[T]{factory: factory}
}

// Instance возвращает экземпляр работающего или останавливаемого сервиса.
func (s *service[T]) Instance() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		return s.current.instance
	}
	var zero T
	return zero
}

// State сообщает, на каком этапе жизненного цикла находится сервис.
func (s *service[T]) State() lifecycle.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Start запускает сервис и возвращает канал результата текущего запуска.
func (s *service[T]) Start() <-chan error {
	for {
		s.mu.Lock()
		run := s.current
		if run == nil {
			// Резервируем запуск до вызова фабрики: параллельные Start получат
			// тот же результат, даже если создание экземпляра ещё не завершено.
			run = &execution[T]{ready: make(chan struct{}), result: make(chan error, 1)}
			s.current = run
			s.mu.Unlock()
			s.launch(run)
			return run.result
		}
		stopping := s.state == lifecycle.Stopping
		s.mu.Unlock()
		if !stopping {
			<-run.ready
			return run.result
		}
		<-run.stopped
	}
}

// launch вызывает фабрику и публикует экземпляр. Ошибку запуска передаёт
// отдельно, чтобы не задерживать Start чтением канала фабрики.
func (s *service[T]) launch(run *execution[T]) {
	instance, source := s.factory()
	if isNilInstance(instance) {
		s.mu.Lock()
		// Экземпляр не создан: новый Start может повторить запуск, даже если
		// предыдущая ошибка ещё не получена из канала фабрики.
		s.current = nil
		close(run.ready)
		s.mu.Unlock()
		go func() {
			err := <-source
			run.result <- err
			close(run.result)
		}()
		return
	}

	s.mu.Lock()
	run.instance = instance
	run.stopped = make(chan struct{})
	run.shutdownDone = make(chan struct{})
	run.watchDone = make(chan struct{})
	s.transition(lifecycle.Running, instance)
	close(run.ready)
	s.mu.Unlock()
	go s.watch(run, source)
}

// watch переводит сервис к остановке при завершении компонента. Не переводит
// его в Stopped: окончательную очистку выполняет владелец Stop или Abort.
func (s *service[T]) watch(run *execution[T], source <-chan error) {
	defer close(run.watchDone)
	defer close(run.result)
	for {
		select {
		case <-run.shutdownDone:
			return
		case err, open := <-source:
			if open && err == nil {
				continue
			}
			s.mu.Lock()
			var abort func() error
			// После начала остановки ошибки компонента больше не публикуются
			// в result: результат остановки вернёт Stop или Abort.
			if s.state == lifecycle.Running {
				s.transition(lifecycle.Stopping, run.instance)
				if err != nil {
					abort = run.abortFunc()
				}
			}
			s.mu.Unlock()
			if abort != nil {
				_ = abort()
				run.result <- err
			}
			return
		}
	}
}

// Abort прерывает работу экземпляра без ожидания завершения текущих операций
// или уже начатой плавной остановки.
func (s *service[T]) Abort() error {
	s.mu.Lock()
	if s.state == lifecycle.Stopped {
		s.mu.Unlock()
		return nil
	}
	run := s.current
	first := !run.stopStarted
	if first {
		s.beginStop(run)
	}
	abort := run.abortFunc()
	s.mu.Unlock()

	err := abort()
	if first {
		s.finishStop(run, err)
	}
	return err
}

// Stop останавливает экземпляр или ждёт результата уже начатой остановки.
func (s *service[T]) Stop(ctx context.Context) error {
	s.mu.Lock()
	if s.state == lifecycle.Stopped {
		s.mu.Unlock()
		return nil
	}
	run := s.current
	if run.stopStarted {
		// Контекст повторного вызова ограничивает только его ожидание.
		s.mu.Unlock()
		select {
		case <-run.stopped:
			return run.stopErr
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.beginStop(run)
	s.mu.Unlock()

	// Shutdown выполняется вне mu, чтобы Abort мог прервать экземпляр,
	// не дожидаясь возврата Shutdown.
	err := run.instance.Shutdown(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		if err == nil {
			err = ctxErr
		} else if !errors.Is(err, ctxErr) {
			err = errors.Join(err, ctxErr)
		}
		s.mu.Lock()
		abort := run.abortFunc()
		s.mu.Unlock()
		if abortErr := abort(); abortErr != nil {
			err = errors.Join(err, abortErr)
		}
	}
	s.finishStop(run, err)
	return err
}

// beginStop вызывается под mu.
func (s *service[T]) beginStop(run *execution[T]) {
	run.stopStarted = true
	// Наблюдатель мог уже перевести сервис в Stopping, но не назначает
	// владельца окончательной очистки. Повторно уведомлять о переходе не нужно.
	if s.state == lifecycle.Running {
		s.transition(lifecycle.Stopping, run.instance)
	}
}

// abortFunc вызывается под mu. Все пути прерывания используют один вызов Abort.
func (run *execution[T]) abortFunc() func() error {
	if done := run.abortDone; done != nil {
		return func() error {
			<-done
			return run.abortErr
		}
	}
	done := make(chan struct{})
	// Назначаем исполнителя под mu, но Abort вызовут без блокировки.
	// Закрытие done публикует сохранённую ошибку для остальных вызовов.
	run.abortDone = done
	return func() error {
		defer close(done)
		run.abortErr = run.instance.Abort()
		return run.abortErr
	}
}

// finishStop дожидается наблюдателя и начатого Abort, публикует результат
// остановки и разрешает запуск нового экземпляра.
func (s *service[T]) finishStop(run *execution[T], err error) {
	close(run.shutdownDone)
	<-run.watchDone

	s.mu.Lock()
	// Не разрешаем перезапуск, пока параллельный Abort ещё прерывает работу экземпляра.
	if done := run.abortDone; done != nil {
		s.mu.Unlock()
		<-done
		s.mu.Lock()
	}
	// Результат и состояние должны стать видимы до пробуждения ожидающих Stop и Start.
	run.stopErr = err
	s.current = nil
	s.transition(lifecycle.Stopped, run.instance)
	close(run.stopped)
	s.mu.Unlock()
}

// RegisterOnStart регистрирует обработчик запуска экземпляра.
func (s *service[T]) RegisterOnStart(f func(T)) {
	s.register(lifecycle.Running, f)
}

// RegisterOnStopping регистрирует обработчик перехода к остановке экземпляра.
func (s *service[T]) RegisterOnStopping(f func(T)) {
	s.register(lifecycle.Stopping, f)
}

// RegisterOnStopped регистрирует обработчик завершения остановки.
func (s *service[T]) RegisterOnStopped(f func()) {
	s.register(lifecycle.Stopped, func(T) { f() })
}

// register добавляет обработчик будущих переходов, не воспроизводя уже случившиеся.
func (s *service[T]) register(state lifecycle.State, f func(T)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[state] = append(s.handlers[state], f)
}

// transition вызывается под mu. Уведомления следуют в порядке переходов,
// но обработчик может вызвать Start или Stop, не блокируя сам переход.
func (s *service[T]) transition(state lifecycle.State, instance T) {
	s.state = state
	handlers := s.handlers[state]
	if len(handlers) == 0 {
		return
	}
	// Новое уведомление ждёт предыдущее. Смена состояния и методы сервиса
	// при этом не ждут пользовательских обработчиков.
	previous := s.lastCallback
	done := make(chan struct{})
	s.lastCallback = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		for _, handle := range handlers {
			handle(instance)
		}
	}()
}

// isNilInstance распознаёт и пустой интерфейс, и типизированный nil из фабрики.
func isNilInstance(instance lifecycle.Closable) bool {
	if instance == nil {
		return true
	}
	value := reflect.ValueOf(instance)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
