package opts

// Option определяет опцию функции.
type Option[T any] func(*T)

// Apply загружает и возвращает опции
func Apply[T any](options ...Option[T]) T {
	var o T
	for _, option := range options {
		option(&o)
	}
	return o
}
