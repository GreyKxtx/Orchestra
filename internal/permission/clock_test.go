package permission

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// A limit runs on the work's time only, and ends as an ordinary timeout does.
func TestClock_StandsStillWhileThePersonIsAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		outer, outerClock := WithClock(context.Background())
		outerCtx, stopOuter := outerClock.WithTimeout(outer, 10*time.Second)
		defer stopOuter()
		inner, clock := WithClock(outerCtx)
		limited, stop := clock.WithTimeout(inner, 5*time.Second)
		defer stop()
		ctx, cancel := context.WithCancelCause(limited)
		defer cancel(nil)

		time.Sleep(3 * time.Second)
		first := Asking(ctx)
		time.Sleep(time.Hour)
		second := Asking(ctx) // two questions at once are one wait
		first()
		first()
		time.Sleep(time.Hour)
		if clock.Asked() != 2*time.Hour {
			t.Errorf("asked for %v", clock.Asked())
		}
		second()
		time.Sleep(2*time.Second - time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Fatalf("ended after 5 s of work less a moment: %v", ctx.Err())
		}
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) || !errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			t.Fatalf("ended with %v, cause %v", ctx.Err(), context.Cause(ctx))
		}
		if outerCtx.Err() != nil {
			t.Fatal("what started it ran out with it")
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if outerCtx.Err() == nil {
			t.Fatal("what started it has no limit any more")
		}
	})
}

// A limit set during a question starts after it; one taken back never comes.
func TestClock_LimitsSetAndTakenBackDuringAQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, clock := WithClock(context.Background())
		answered := Asking(ctx)
		var late, never atomic.Bool
		clock.After(time.Second, func() { late.Store(true) })
		cancel := clock.After(time.Second, func() { never.Store(true) })
		time.Sleep(time.Minute)
		cancel()
		answered()
		time.Sleep(time.Second - time.Millisecond)
		synctest.Wait()
		if late.Load() {
			t.Error("the question's time was counted")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if !late.Load() || never.Load() {
			t.Errorf("late %v, taken back %v", late.Load(), never.Load())
		}
	})
}

// The turn's own end is not held up by a question, and keeps its reason.
func TestClock_TheParentsEndReachesTheWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopped := errors.New("stopped")
		turn, end := context.WithCancelCause(context.Background())
		ctx, clock := WithClock(turn)
		limited, stop := clock.WithTimeout(ctx, time.Second)
		defer stop()
		work, cancel := context.WithCancel(limited)
		defer cancel()
		defer Asking(work)()
		end(stopped)
		synctest.Wait()
		if !errors.Is(work.Err(), context.Canceled) || !errors.Is(context.Cause(work), stopped) {
			t.Fatalf("%v, cause %v", work.Err(), context.Cause(work))
		}
	})
}
