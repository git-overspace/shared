package lifecycle

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

type shutdownFunc func(context.Context) error

func (shutdownFunc) Abort() error { return nil }

func (f shutdownFunc) Shutdown(ctx context.Context) error { return f(ctx) }

type abortable struct {
	shutdownFunc
	abort func() error
}

func (c abortable) Abort() error { return c.abort() }

func TestSyncShutdownStopsComponentsInOrder(t *testing.T) {
	firstErr := errors.New("first component shutdown failed")
	finalErr := errors.New("final component shutdown failed")
	var calls []string
	component := func(name string, result error) shutdownFunc {
		return func(context.Context) error {
			calls = append(calls, name)
			return result
		}
	}

	var closer Closer
	err := closer.SyncShutdown(t.Context(), component("final", finalErr),
		component("first", firstErr), nil, component("second", nil))
	if !errors.Is(err, firstErr) || !errors.Is(err, finalErr) {
		t.Errorf("SyncShutdown() = %v, want both shutdown errors", err)
	}
	if want := []string{"first", "second", "final"}; !slices.Equal(calls, want) {
		t.Errorf("shutdown calls = %v, want %v", calls, want)
	}
}

func TestAbortKeepsFirstResult(t *testing.T) {
	firstErr := errors.New("first component abort failed")
	secondErr := errors.New("second component abort failed")
	var calls []string
	component := func(name string, result error) abortable {
		return abortable{abort: func() error {
			calls = append(calls, name)
			return result
		}}
	}

	var closer Closer
	err := closer.Abort(component("first", firstErr), nil, component("second", secondErr))
	if !errors.Is(err, firstErr) || !errors.Is(err, secondErr) {
		t.Errorf("Abort() = %v, want both abort errors", err)
	}
	if got := closer.Abort(component("later", nil)); got != err {
		t.Errorf("repeated Abort() = %v, want saved result %v", got, err)
	}
	if want := []string{"first", "second"}; !slices.Equal(calls, want) {
		t.Errorf("abort calls = %v, want %v", calls, want)
	}
}

func TestAsyncShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	firstErr := errors.New("first component failed")
	secondErr := errors.New("second component failed")
	lastErr := errors.New("final component failed")
	orderErr := errors.New("final component ran before the group completed")

	started := make(chan struct{}, 2)
	finished := make(chan struct{}, 2)
	release := make(chan struct{})
	component := func(result error) shutdownFunc {
		return func(ctx context.Context) error {
			started <- struct{}{}
			select {
			case <-release:
				finished <- struct{}{}
				return result
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	last := shutdownFunc(func(context.Context) error {
		if len(finished) != cap(finished) {
			return orderErr
		}
		return lastErr
	})

	var closer Closer
	result := make(chan error, 1)
	go func() {
		result <- closer.AsyncShutdown(ctx, last, component(firstErr), nil, component(secondErr))
	}()

	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("both components must start before either completes")
		}
	}
	close(release)

	select {
	case err := <-result:
		for _, want := range []error{firstErr, secondErr, lastErr} {
			if !errors.Is(err, want) {
				t.Errorf("AsyncShutdown() error = %v, missing %v", err, want)
			}
		}
		if got := closer.SyncShutdown(ctx, nil); got != err {
			t.Errorf("SyncShutdown() error = %v, want cached %v", got, err)
		}
	case <-ctx.Done():
		t.Fatal("AsyncShutdown() did not return")
	}

	var empty Closer
	if err := empty.AsyncShutdown(ctx, nil, nil); err != nil {
		t.Errorf("AsyncShutdown() with no components returned %v", err)
	}
}

func TestShutdownAbortsAllComponentsOnCancellation(t *testing.T) {
	modes := []struct {
		name     string
		shutdown func(*Closer, context.Context, Closable, ...Closable) error
	}{
		{name: "sync", shutdown: (*Closer).SyncShutdown},
		{name: "async", shutdown: (*Closer).AsyncShutdown},
	}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			guard, stop := context.WithTimeout(t.Context(), 5*time.Second)
			defer stop()

			abortErr := errors.New("abort failed")
			shutdownErr := errors.New("shutdown failed")
			started := make(chan struct{})
			var aborted []string
			component := func(name string, result error) abortable {
				released := make(chan struct{})
				return abortable{
					shutdownFunc: func(context.Context) error {
						if name == "first" {
							close(started)
						}
						select {
						case <-released:
							return result
						case <-guard.Done():
							return guard.Err()
						}
					},
					abort: func() error {
						aborted = append(aborted, name)
						close(released)
						return abortErr
					},
				}
			}

			var closer Closer
			first := component("first", shutdownErr)
			second := component("second", nil)
			last := component("final", nil)
			result := make(chan error, 1)
			go func() { result <- mode.shutdown(&closer, ctx, last, first, nil, second) }()

			select {
			case <-started:
			case <-guard.Done():
				t.Fatal("shutdown did not start")
			}
			cancel()
			select {
			case err := <-result:
				for _, want := range []error{context.Canceled, shutdownErr, abortErr} {
					if !errors.Is(err, want) {
						t.Errorf("shutdown error = %v, missing %v", err, want)
					}
				}
				if len(aborted) != 3 || aborted[0] != "first" || aborted[1] != "second" || aborted[2] != "final" {
					t.Errorf("aborted = %v, want [first second final]", aborted)
				}
			case <-guard.Done():
				t.Fatal("shutdown did not return after cancellation")
			}
		})
	}
}

func TestShutdownAbortsIfContextIsAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	calls := 0
	component := abortable{
		shutdownFunc: func(context.Context) error { return nil },
		abort: func() error {
			calls++
			return nil
		},
	}

	var closer Closer
	if err := closer.SyncShutdown(ctx, component); !errors.Is(err, context.Canceled) {
		t.Errorf("SyncShutdown() = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Errorf("Abort() called %d times, want 1", calls)
	}
}

func TestShutdownPreservesDeadlineExceeded(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()

	var closer Closer
	if err := closer.SyncShutdown(ctx, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("SyncShutdown() = %v, want context.DeadlineExceeded", err)
	}
}

func TestShutdownWaiterReceivesSharedResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdownErr := errors.New("component shutdown failed")
		release := make(chan struct{})
		component := shutdownFunc(func(context.Context) error {
			<-release
			return shutdownErr
		})

		var closer Closer
		primary := make(chan error, 1)
		go func() { primary <- closer.SyncShutdown(t.Context(), component) }()
		synctest.Wait()

		waiter := make(chan error, 1)
		go func() { waiter <- closer.AsyncShutdown(t.Context(), nil) }()
		synctest.Wait()
		if len(waiter) != 0 {
			t.Error("AsyncShutdown() returned before the primary shutdown finished")
		}
		close(release)

		result := <-primary
		if !errors.Is(result, shutdownErr) {
			t.Errorf("SyncShutdown() = %v, want %v", result, shutdownErr)
		}
		if got := <-waiter; got != result {
			t.Errorf("AsyncShutdown() = %v, want shared result %v", got, result)
		}

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		if got := closer.SyncShutdown(canceled, nil); got != result {
			t.Errorf("SyncShutdown() with canceled waiter = %v, want cached result %v", got, result)
		}
	})
}

func TestShutdownWaitCancellationReportsWhetherOperationContinues(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	guard, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()

	started := make(chan struct{})
	release := make(chan struct{})
	component := shutdownFunc(func(context.Context) error {
		close(started)
		select {
		case <-release:
		case <-guard.Done():
		}
		return nil
	})

	var closer Closer
	result := make(chan error, 1)
	go func() { result <- closer.SyncShutdown(ctx, component) }()
	select {
	case <-started:
	case <-guard.Done():
		t.Fatal("shutdown did not start")
	}

	waiter, cancelWaiter := context.WithCancel(t.Context())
	cancelWaiter()

	err := closer.AsyncShutdown(waiter, nil)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrShutdownInProgress) {
		t.Errorf("wait error = %v, want context.Canceled and ErrShutdownInProgress", err)
	}
	if ctx.Err() != nil {
		t.Errorf("main context was canceled by a waiter: %v", ctx.Err())
	}

	cancel()
	err = closer.AsyncShutdown(waiter, nil)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrShutdownInProgress) {
		t.Errorf("wait error = %v, want cancellation without ErrShutdownInProgress", err)
	}

	close(release)
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrShutdownInProgress) {
			t.Errorf("shutdown error = %v, want cancellation without ErrShutdownInProgress", err)
		}
	case <-guard.Done():
		t.Fatal("shutdown did not return")
	}
}
