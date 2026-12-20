package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"git.overspace/lifecycle"
	"git.overspace/lifecycle/service"
)

type component struct {
	abort    func() error
	shutdown func(context.Context) error
}

func (c *component) Abort() error                       { return c.abort() }
func (c *component) Shutdown(ctx context.Context) error { return c.shutdown(ctx) }

func TestLaunchFailureAndConcurrentStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var newService lifecycle.ServiceFactory[*component] = service.New[*component]
		source := make(chan error)
		release := make(chan struct{})
		calls := 0
		svc := newService(func() (*component, <-chan error) {
			calls++
			if calls == 1 {
				<-release
				return nil, source
			}
			return &component{shutdown: func(context.Context) error { return nil }}, source
		})
		results := make(chan (<-chan error), 2)
		for range 2 {
			go func() { results <- svc.Start() }()
		}
		synctest.Wait()
		close(release)
		first, second := <-results, <-results
		if calls != 1 || first != second || first == source {
			t.Fatal("concurrent starts must share one launch and one separate result channel")
		}
		failure := errors.New("listen failed")
		source <- failure
		if err := <-first; err != failure {
			t.Fatalf("launch result = %v, want %v", err, failure)
		}
		assertClosed(t, first)
		if svc.State() != lifecycle.Stopped || svc.Instance() != nil {
			t.Fatal("failed launch published an instance")
		}
		next := svc.Start()
		if calls != 2 || next == first || svc.Instance() == nil || svc.State() != lifecycle.Running {
			t.Fatal("retry did not start a new instance")
		}
		if err := svc.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertClosed(t, next)
	})
}

func TestComponentExit(t *testing.T) {
	for _, name := range []string{"error", "clean"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				source := make(chan error)
				allowAbort := make(chan struct{})
				var aborts, shutdowns int
				instance := &component{
					abort: func() error {
						aborts++
						<-allowAbort
						return errors.New("abort failed")
					},
					shutdown: func(context.Context) error {
						shutdowns++
						return nil
					},
				}
				svc := service.New(func() (*component, <-chan error) { return instance, source })
				var events []lifecycle.State
				record := func(state lifecycle.State, got *component) {
					if got != instance {
						t.Error("notified with wrong instance")
					}
					events = append(events, state)
				}
				svc.RegisterOnStart(func(c *component) { record(lifecycle.Running, c) })
				svc.RegisterOnStopping(func(c *component) { record(lifecycle.Stopping, c) })
				svc.RegisterOnStopped(func() { events = append(events, lifecycle.Stopped) })

				result := svc.Start()
				if svc.Start() != result {
					t.Fatal("repeated Start returned a different channel")
				}
				if name == "error" {
					want := errors.New("serve failed")
					source <- want
					synctest.Wait()
					select {
					case <-result:
						t.Fatal("result published before Abort returned")
					default:
					}
					if aborts != 1 {
						t.Fatal("Abort was not called on component error")
					}
					close(allowAbort)
					if err := <-result; err != want {
						t.Fatalf("serve result = %v, want original error", err)
					}
				} else {
					close(source)
				}
				assertClosed(t, result)
				if svc.State() != lifecycle.Stopping || svc.Instance() != instance {
					t.Fatal("component exit must retain the stopping instance")
				}
				if name == "clean" && aborts != 0 {
					t.Fatal("clean exit called Abort")
				}
				if err := svc.Stop(t.Context()); err != nil || shutdowns != 1 {
					t.Fatalf("Stop after component exit: err=%v shutdowns=%d", err, shutdowns)
				}
				synctest.Wait()
				if !slices.Equal(events, []lifecycle.State{lifecycle.Running, lifecycle.Stopping, lifecycle.Stopped}) {
					t.Fatalf("unexpected transitions: %v", events)
				}
			})
		})
	}
}

func TestErrorDuringStopAndRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source := make(chan error)
		release := make(chan struct{})
		want := errors.New("shutdown failed")
		first := &component{shutdown: func(context.Context) error {
			source <- errors.New("listener closed during shutdown")
			<-release
			return want
		}}
		second := &component{shutdown: func(context.Context) error { return nil }}
		instances := []*component{first, second}
		svc := service.New(func() (*component, <-chan error) {
			instance := instances[0]
			instances = instances[1:]
			return instance, source
		})

		result := svc.Start()
		stops := make(chan error, 2)
		go func() { stops <- svc.Stop(t.Context()) }()
		assertClosed(t, result)
		if svc.State() != lifecycle.Stopping || svc.Instance() != first {
			t.Fatal("error during Stop ended shutdown early")
		}
		go func() { stops <- svc.Stop(t.Context()) }()
		restarted := make(chan (<-chan error), 1)
		go func() { restarted <- svc.Start() }()
		synctest.Wait()
		if len(stops) != 0 || len(restarted) != 0 {
			t.Fatal("Stop waiter or restart returned before shutdown finished")
		}
		close(release)
		if a, b := <-stops, <-stops; a != want || b != want {
			t.Fatalf("stop errors = (%v, %v), want shared shutdown error", a, b)
		}
		next := <-restarted
		if next == result || svc.Instance() != second {
			t.Fatal("restart did not publish the second instance")
		}
		if err := svc.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertClosed(t, next)
		if err := svc.Stop(t.Context()); err != nil || svc.Instance() != nil || svc.State() != lifecycle.Stopped {
			t.Fatal("Stop after shutdown must have no effect")
		}
	})
}

func TestOnlyFirstStopContextForcesAbort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var aborts int
		svc := service.New(func() (*component, <-chan error) {
			return &component{
				shutdown: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() },
				abort:    func() error { aborts++; return nil },
			}, make(chan error)
		})
		result := svc.Start()
		ctx, cancel := context.WithCancel(t.Context())
		first := make(chan error, 1)
		go func() { first <- svc.Stop(ctx) }()
		synctest.Wait()
		waiter, cancelWaiter := context.WithCancel(t.Context())
		cancelWaiter()
		if err := svc.Stop(waiter); err != context.Canceled || aborts != 0 {
			t.Fatalf("canceled waiter: err=%v aborts=%d", err, aborts)
		}
		cancel()
		if err := <-first; err != context.Canceled || aborts != 1 {
			t.Fatalf("canceled owner: err=%v aborts=%d", err, aborts)
		}
		assertClosed(t, result)
	})
}

func TestStopPreservesDeadlineAndComponentError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdownErr := errors.New("component shutdown failed")
		var aborts int
		svc := service.New(func() (*component, <-chan error) {
			return &component{
				shutdown: func(ctx context.Context) error {
					<-ctx.Done()
					return errors.Join(shutdownErr, ctx.Err())
				},
				abort: func() error { aborts++; return nil },
			}, make(chan error)
		})
		result := svc.Start()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		err := svc.Stop(ctx)
		if !errors.Is(err, shutdownErr) || !errors.Is(err, context.DeadlineExceeded) || aborts != 1 {
			t.Fatalf("Stop = %v, aborts = %d; want component error, context deadline and one abort", err, aborts)
		}
		assertClosed(t, result)
	})
}

func TestAbortStopsWithoutShutdown(t *testing.T) {
	var aborts int
	want := errors.New("abort failed")
	svc := service.New(func() (*component, <-chan error) {
		return &component{
			abort: func() error { aborts++; return want },
			shutdown: func(context.Context) error {
				t.Error("Abort called Shutdown")
				return nil
			},
		}, make(chan error)
	})
	if err := svc.Abort(); err != nil {
		t.Fatalf("Abort before Start = %v, want nil", err)
	}

	result := svc.Start()
	if err := svc.Abort(); err != want {
		t.Fatalf("Abort = %v, want %v", err, want)
	}
	assertClosed(t, result)
	if svc.State() != lifecycle.Stopped || svc.Instance() != nil {
		t.Fatal("Abort left the service running")
	}
	if err := svc.Abort(); err != nil || aborts != 1 {
		t.Fatalf("Abort after stop = %v, aborts = %d; want nil, 1", err, aborts)
	}
}

func TestAbortDoesNotWaitForStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		want := errors.New("abort failed")
		var aborts int
		svc := service.New(func() (*component, <-chan error) {
			return &component{
				abort:    func() error { aborts++; return want },
				shutdown: func(context.Context) error { <-release; return nil },
			}, make(chan error)
		})
		result := svc.Start()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stopped := make(chan error, 1)
		go func() { stopped <- svc.Stop(ctx) }()
		synctest.Wait()

		if err := svc.Abort(); err != want {
			t.Fatalf("Abort during Stop = %v, want %v", err, want)
		}
		if svc.State() != lifecycle.Stopping || len(stopped) != 0 {
			t.Fatal("service stopped before Stop returned")
		}
		cancel()
		close(release)
		if err := <-stopped; !errors.Is(err, context.Canceled) || !errors.Is(err, want) || aborts != 1 {
			t.Fatalf("Stop after Abort = %v, aborts = %d; want canceled context, abort error and one abort", err, aborts)
		}
		assertClosed(t, result)
	})
}

func TestStopWaitsForConcurrentAbortBeforeRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		releaseShutdown, releaseAbort := make(chan struct{}), make(chan struct{})
		first := &component{
			shutdown: func(context.Context) error { <-releaseShutdown; return nil },
			abort:    func() error { <-releaseAbort; return nil },
		}
		second := &component{shutdown: func(context.Context) error { return nil }}
		instances := []*component{first, second}
		svc := service.New(func() (*component, <-chan error) {
			instance := instances[0]
			instances = instances[1:]
			return instance, make(chan error)
		})
		svc.Start()
		stopped := make(chan error, 1)
		go func() { stopped <- svc.Stop(t.Context()) }()
		synctest.Wait()
		aborted := make(chan error, 1)
		go func() { aborted <- svc.Abort() }()
		synctest.Wait()
		close(releaseShutdown)

		restarted := make(chan (<-chan error), 1)
		go func() { restarted <- svc.Start() }()
		synctest.Wait()
		if len(stopped) != 0 || len(restarted) != 0 {
			t.Fatal("Stop or restart completed while Abort was still running")
		}

		close(releaseAbort)
		if err := <-aborted; err != nil {
			t.Fatal(err)
		}
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
		result := <-restarted
		if svc.Instance() != second {
			t.Fatal("restart did not publish the second instance")
		}
		if err := svc.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertClosed(t, result)
	})
}

func assertClosed(t *testing.T, ch <-chan error) {
	t.Helper()
	if err, ok := <-ch; ok {
		t.Fatalf("expected closed channel, received %v", err)
	}
}
