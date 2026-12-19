package log

// ErrorLogger интерфейс записи сообщений в журнал с отдельными методами для ошибок.
type ErrorLogger interface {
	// Error записывает сообщение об ошибке из аргументов.
	Error(v ...any)
	// Errorln записывает сообщение об ошибке из аргументов с завершающим переводом строки.
	Errorln(v ...any)
	// Errorf записывает сообщение об ошибке по строке формата.
	Errorf(format string, v ...any)
}

// PrintLogger интерфейс записи сообщений в журнал; разрешены только методы Print.
type PrintLogger interface {
	// Print записывает сообщение из аргументов.
	Print(v ...any)
	// Println записывает сообщение из аргументов с завершающим переводом строки.
	Println(v ...any)
	// Printf записывает сообщение по строке формата.
	Printf(format string, v ...any)
}

// Logger ограничивает используемые в компонентах стандартные методы логирования.
type Logger interface {
	PrintLogger
}
