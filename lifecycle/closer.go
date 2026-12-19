package lifecycle

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// Closer координатор немедленной и плавной остановки группы компонентов.
type Closer struct {
	abortOnce           sync.Once
	abortErr            error
	shutdownMu          sync.Mutex
	shutdownDone        chan struct{}
	shutdownContextDone <-chan struct{}
	shutdownErr         error
}

// Abort однократно прерывает работу переданных компонентов без ожидания
// завершения их текущих операций. Компоненты прерываются в порядке передачи.
func (c *Closer) Abort(closable ...Closable) error {
	c.abortOnce.Do(func() {
		errs := []error{}
		for _, closer := range closable {
			if closer != nil {
				errs = append(errs, closer.Abort())
			}
		}
		c.abortErr = errors.Join(errs...)
	})
	return c.abortErr
}

// SyncShutdown однократно запускает плавную остановку компонентов
// и ожидает её завершения или отмены контекста.
// Компоненты переданные в `closables`] закрываются в том порядке, в каком переданы в параметрах.
// Последним закрывается компонент переданный в `closable`. Переданный вместо компонента `nil` игнорируется.
func (c *Closer) SyncShutdown(ctx context.Context, closable Closable, closables ...Closable) error {
	return c.shutdown(ctx, closable, closables, func() []error {
		var errs []error
		for _, closer := range closables {
			if closer != nil {
				errs = append(errs, closer.Shutdown(ctx))
			}
		}
		return errs
	})
}

// AsyncShutdown запускает плавную остановку группы компонентов одновременно
// и дожидается её завершения, прежде чем остановить заключительный компонент.
// Переданный вместо компонента nil игнорируется. Вместе с SyncShutdown
// использует один запуск остановки и возвращает общий результат.
func (c *Closer) AsyncShutdown(ctx context.Context, closable Closable, closable_ ...Closable) error {
	return c.shutdown(ctx, closable, closable_, func() []error {
		errs := make([]error, len(closable_))
		var group sync.WaitGroup
		for i, closer := range closable_ {
			if closer != nil {
				group.Go(func() {
					// У каждой горутины свой индекс: ошибки сохраняются в порядке компонентов.
					errs[i] = closer.Shutdown(ctx)
				})
			}
		}
		group.Wait()
		return errs
	})
}

// shutdown координирует общий для SyncShutdown и AsyncShutdown запуск.
// Только первый вызов выполняет переданную стратегию остановки и сохраняет результат.
func (c *Closer) shutdown(ctx context.Context, closable Closable, closables []Closable, shutdownGroup func() []error) error {
	done, first := c.beginShutdown(ctx)
	if !first {
		return c.waitShutdown(ctx, done)
	}

	// Регистрируем обработчик до первого Shutdown, чтобы Abort мог прервать даже его.
	finishAbort := c.abortOnShutdownCancel(ctx, closable, closables)
	errs := shutdownGroup()
	if closable != nil {
		errs = append(errs, closable.Shutdown(ctx))
	}
	errs = append(errs, finishAbort()...)

	// Закрытие канала публикует результат для ожидающих, поэтому записываем его первым.
	c.shutdownErr = errors.Join(errs...)
	close(done)
	return c.shutdownErr
}

// beginShutdown выделяет право выполнить остановку ровно одному вызову.
// Все вызовы получают общий канал, который закрывает инициатор после записи результата.
func (c *Closer) beginShutdown(ctx context.Context) (done chan struct{}, first bool) {
	c.shutdownMu.Lock()
	defer c.shutdownMu.Unlock()

	if c.shutdownDone != nil {
		return c.shutdownDone, false
	}
	c.shutdownDone = make(chan struct{})
	c.shutdownContextDone = ctx.Done()
	return c.shutdownDone, true
}

// waitShutdown возвращает результат начатой остановки или ошибку контекста ожидающего.
// Отмена ожидания не влияет на саму остановку.
func (c *Closer) waitShutdown(ctx context.Context, done <-chan struct{}) error {
	// Уже готовый результат важнее ошибки контекста: оба канала могут быть закрыты.
	select {
	case <-done:
		return c.shutdownErr
	default:
	}
	select {
	case <-done:
		return c.shutdownErr
	case <-ctx.Done():
		return c.shutdownWaitError(ctx.Err(), done)
	}
}

// shutdownWaitError отличает отмену ожидания от отмены общей остановки.
func (c *Closer) shutdownWaitError(err error, done <-chan struct{}) error {
	select {
	case <-done:
		return c.shutdownErr
	default:
	}
	select {
	case <-c.shutdownContextDone:
		return err
	default:
		return errors.Join(err, ErrShutdownInProgress)
	}
}

// abortOnShutdownCancel регистрирует принудительную остановку группы при отмене контекста.
// Возвращённая функция снимает обработчик или собирает его ошибки; её вызывают
// один раз после возврата всех Shutdown.
func (c *Closer) abortOnShutdownCancel(ctx context.Context, closable Closable, closables []Closable) func() []error {
	abortDone := make(chan struct{})
	var abortErr error
	abort := func() {
		abortErr = c.Abort(slices.Concat(closables, []Closable{closable})...)
		close(abortDone)
	}
	stopAbort := context.AfterFunc(ctx, abort)

	return func() []error {
		if stopAbort() {
			// Обработчик не запустится. Если контекст уже отменён, выполняем Abort сами.
			if ctx.Err() == nil {
				return nil
			}
			abort()
		} else {
			// AfterFunc не ждёт завершения обработчика: результат можно читать только после сигнала.
			<-abortDone
		}
		return []error{ctx.Err(), abortErr}
	}
}
