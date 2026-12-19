package log

import (
	"log"
	"strings"
)

type stdWriter struct {
	logger Logger
}

type errWriter struct {
	logger ErrorLogger
}

type nullWriter struct{}

// SafeLog адаптер возвращающий "null" логер, если логер не определен.
func SafeLog(logger Logger) Logger {
	if logger == nil {
		return log.New(nullWriter{}, "", 0)
	}
	return logger
}

// ErrorLog адаптер для логирования стандартных компонентов, таких как [http.Server].
// Пример использования: http.Server{ErrorLog: log.ErrorLog(logger)}
func ErrorLog(logger Logger) *log.Logger {
	if logger, ok := logger.(ErrorLogger); ok {
		return log.New(errWriter{logger}, "", 0)
	}
	if logger, ok := logger.(PrintLogger); ok {
		return log.New(stdWriter{logger}, "", 0)
	}
	return nil
}

// Write передаёт сообщение в обычный журнал без завершающего перевода строки.
func (w stdWriter) Write(p []byte) (int, error) {
	w.logger.Print(strings.TrimSuffix(string(p), "\n"))
	return len(p), nil
}

// Write передаёт сообщение в журнал ошибок без завершающего перевода строки.
func (w errWriter) Write(p []byte) (int, error) {
	w.logger.Error(strings.TrimSuffix(string(p), "\n"))
	return len(p), nil
}

// Write передаёт сообщение "в никуда".
func (w nullWriter) Write(p []byte) (int, error) {
	return len(p), nil
}
