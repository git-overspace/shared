package lifecycle

import (
	"context"
)

// Closable описывает компонент с немедленной и плавной остановкой.
type Closable interface {
	// Abort прерывает работу компонента без ожидания завершения текущих операций.
	Abort() error
	// Shutdown работа компонента переводится в режим завершения работы с ожиданием завершения
	// текущих операций или отмены контекста.
	Shutdown(ctx context.Context) error
}
