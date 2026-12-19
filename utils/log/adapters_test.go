package log

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"slices"
	"testing"
)

type recordingLogger struct {
	*log.Logger
	errors []string
}

func (l *recordingLogger) Error(values ...any) {
	l.errors = append(l.errors, fmt.Sprint(values...))
}

func (l *recordingLogger) Errorln(values ...any) {
	l.Error(fmt.Sprintln(values...))
}

func (l *recordingLogger) Errorf(format string, values ...any) {
	l.Error(fmt.Sprintf(format, values...))
}

func TestSafeLog(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	if got := SafeLog(logger); got != logger {
		t.Error("SafeLog() replaced a non-nil logger")
	}

	var output bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previousOutput) })

	fallback := SafeLog(nil)
	if fallback == nil {
		t.Fatal("SafeLog(nil) returned nil")
	}
	fallback.Print("discarded message")
	fallback.Println("discarded line")
	fallback.Printf("discarded value: %d", 42)
	if got := output.String(); got != "" {
		t.Errorf("unexpected output to the standard logger: %q", got)
	}
}

func TestErrorLog(t *testing.T) {
	t.Run("error logger takes precedence", func(t *testing.T) {
		var output bytes.Buffer
		logger := &recordingLogger{Logger: log.New(&output, "", 0)}

		adapter := ErrorLog(logger)
		if adapter == nil {
			t.Fatal("ErrorLog() returned nil for a logger with error methods")
		}
		adapter.Print("server error\ndetails\n\n")
		adapter.Println("request failed", 42)
		adapter.Printf("status: %d", 500)

		want := []string{"server error\ndetails\n", "request failed 42", "status: 500"}
		if !slices.Equal(logger.errors, want) {
			t.Errorf("error messages = %q, want %q", logger.errors, want)
		}
		if output.Len() != 0 {
			t.Errorf("unexpected output to the regular logger: %q", output.String())
		}
	})

	t.Run("falls back to Print", func(t *testing.T) {
		var output bytes.Buffer
		logger := log.New(&output, "", 0)

		adapter := ErrorLog(logger)
		if adapter == nil {
			t.Fatal("ErrorLog() returned nil for a print-only logger")
		}
		adapter.Print("server error")
		adapter.Println("request failed", 42)
		adapter.Printf("status: %d", 500)

		want := "server error\nrequest failed 42\nstatus: 500\n"
		if got := output.String(); got != want {
			t.Errorf("log = %q, want %q", got, want)
		}
	})

	t.Run("no logger", func(t *testing.T) {
		if got := ErrorLog(nil); got != nil {
			t.Errorf("ErrorLog(nil) = %v, want nil", got)
		}
	})
}
