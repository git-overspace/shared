package lifecycle

import (
	"context"
	"errors"
)

// ErrShutdownInProgress означает, что повторный вызов прекратил ожидание,
// пока общий контекст остановки ещё не был отменён и результат не был готов.
var ErrShutdownInProgress = errors.New("shutdown in progress")

// Closable описывает компонент с немедленной и плавной остановкой.
type Closable interface {
	// Abort прерывает работу компонента без ожидания завершения текущих операций.
	Abort() error
	// Shutdown ожидает завершения текущих операций или отмены контекста.
	// Если отмена прерывает ожидание, ошибка включает ctx.Err().
	Shutdown(ctx context.Context) error
}
