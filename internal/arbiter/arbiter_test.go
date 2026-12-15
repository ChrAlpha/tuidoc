package arbiter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

var outcomeNames = map[Outcome]string{Started: "started", NotStarted: "not_started", Dropped: "dropped"}

// program stands in for the session. It logs what the arbiter types and how
// each message ends, and can keep a delivery in the middle of typing.
type program struct {
	hold       chan struct{} // when set, Deliver returns once it receives from hold, or when its ctx ends
	stopHold   chan struct{} // when set, Interrupt returns once it receives from stopHold
	deliverErr error
	stopErr    error
	onResolved func(commandID string, o Outcome)

	mu  sync.Mutex
	log []string
}

func (p *program) record(entry string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, entry)
}

func (p *program) logged() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.log)
}

func (p *program) deliver(ctx context.Context, m Message) error {
	p.record("type " + m.CommandID)
	if p.hold != nil {
		select {
		case <-p.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return p.deliverErr
}

func (p *program) interrupt(context.Context) error {
	p.record("stop")
	if p.stopHold != nil {
		<-p.stopHold
	}
	return p.stopErr
}

func (p *program) resolved(commandID string, o Outcome) {
	p.record(commandID + " " + outcomeNames[o])
	if p.onResolved != nil {
		p.onResolved(commandID, o)
	}
}

func newArbiter(t *testing.T, p *program) *Arbiter {
	t.Helper()
	a := New(Config{Deliver: p.deliver, Interrupt: p.interrupt, Resolved: p.resolved})
	t.Cleanup(a.Close)
	return a
}

func offer(t *testing.T, a *Arbiter, id string) {
	t.Helper()
	if ok, err := a.Offer(id, "text of "+id); !ok || err != nil {
		t.Fatalf("Offer(%q) = %v, %v; want true, nil", id, ok, err)
	}
}

// wantLog lets the bubble finish what the last call started, then checks
// everything the program saw so far.
func wantLog(t *testing.T, p *program, want ...string) {
	t.Helper()
	synctest.Wait()
	if got := p.logged(); !slices.Equal(got, want) {
		t.Fatalf("log %q, want %q", got, want)
	}
}

func wantInterrupt(t *testing.T, a *Arbiter, want bool) {
	t.Helper()
	if sent, err := a.Interrupt(t.Context()); sent != want || err != nil {
		t.Fatalf("Interrupt = %v, %v; want %v, nil", sent, err, want)
	}
}

func TestNothingIsTypedBeforeTheFirstReport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &program{}
		a := newArbiter(t, p)
		offer(t, a, "c1")
		time.Sleep(time.Hour)
		wantLog(t, p)
		a.OnProgramStatus(StateIdle)
		wantLog(t, p, "type c1")
	})
}

func TestStateGatesTyping(t *testing.T) {
	for _, s := range []ProgramState{StateIdle, StateDone, StateError} {
		t.Run("typed in "+s.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				offer(t, a, "c1")
				a.OnProgramStatus(s)
				wantLog(t, p, "type c1")
			})
		})
	}
	for _, s := range []ProgramState{StateWorking, StateBlocked, StateUnknown} {
		t.Run("held in "+s.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				a.OnProgramStatus(StateIdle)
				a.OnProgramStatus(s)
				offer(t, a, "c1")
				time.Sleep(time.Hour)
				wantLog(t, p)
				a.OnProgramStatus(StateDone)
				wantLog(t, p, "type c1")
			})
		})
	}
}

func TestOfferHoldsOneMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &program{hold: make(chan struct{})}
		a := newArbiter(t, p)
		busy := func(when string) {
			t.Helper()
			if ok, err := a.Offer("c9", "x"); ok || !errors.Is(err, ErrBusy) {
				t.Fatalf("Offer(c9) %s = %v, %v; want false, ErrBusy", when, ok, err)
			}
		}
		retry := func(id, when string) {
			t.Helper()
			if ok, err := a.Offer(id, "retried"); ok || err != nil {
				t.Fatalf("Offer(%s) %s = %v, %v; want false, nil", id, when, ok, err)
			}
		}
		if ok, err := a.Offer("", "x"); ok || !errors.Is(err, ErrEmptyCommandID) {
			t.Fatalf("Offer with an empty ID = %v, %v; want false, ErrEmptyCommandID", ok, err)
		}

		offer(t, a, "c1")
		retry("c1", "while held")
		busy("while c1 is held")

		a.OnProgramStatus(StateIdle)
		wantLog(t, p, "type c1")
		retry("c1", "while being typed")
		busy("while c1 is being typed")

		p.hold <- struct{}{}
		wantLog(t, p, "type c1")
		retry("c1", "while its outcome is open")
		busy("while c1 awaits its outcome")

		a.OnProgramStatus(StateWorking)
		wantLog(t, p, "type c1", "c1 started")
		retry("c1", "after its outcome")
		offer(t, a, "c2")
		retry("c1", "as the last typed while c2 is held")
		retry("c2", "while held")
		busy("while c2 is held")

		a.OnProgramStatus(StateDone)
		p.hold <- struct{}{}
		a.OnProgramStatus(StateWorking)
		wantLog(t, p, "type c1", "c1 started", "type c2", "c2 started")
		offer(t, a, "c1") // only the held and the last typed IDs are remembered
	})
}

func TestOutcome(t *testing.T) {
	t.Run("working during typing: started when typing ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			a.OnProgramStatus(StateWorking) // the Enter landed
			a.OnProgramStatus(StateIdle)
			wantLog(t, p, "type c1")
			p.hold <- struct{}{}
			wantLog(t, p, "type c1", "c1 started")
		})
	})
	t.Run("working after typing: started", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			time.Sleep(5*time.Second - time.Nanosecond)
			wantLog(t, p, "type c1")
			a.OnProgramStatus(StateWorking)
			wantLog(t, p, "type c1", "c1 started")
		})
	})
	for _, s := range []ProgramState{StateIdle, StateDone, StateError, StateBlocked, StateUnknown} {
		t.Run("first report after typing "+s.String()+": not started", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				a.OnProgramStatus(StateIdle)
				offer(t, a, "c1")
				wantLog(t, p, "type c1")
				a.OnProgramStatus(s)
				a.OnProgramStatus(StateWorking) // the first report decided
				wantLog(t, p, "type c1", "c1 not_started")
			})
		})
	}
	t.Run("a report during typing other than working decides nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateDone)
			offer(t, a, "c1")
			a.OnProgramStatus(StateIdle) // Codex turns done into idle on the paste
			p.hold <- struct{}{}
			wantLog(t, p, "type c1")
			a.OnProgramStatus(StateWorking)
			wantLog(t, p, "type c1", "c1 started")
		})
	})
	t.Run("no report: not started 5 s after typing, and the next message waits for a report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			time.Sleep(200 * time.Millisecond) // paste, gap, Enter
			p.hold <- struct{}{}               // typing ends now
			time.Sleep(5*time.Second - time.Nanosecond)
			wantLog(t, p, "type c1")
			time.Sleep(time.Nanosecond)
			wantLog(t, p, "type c1", "c1 not_started")

			offer(t, a, "c2")
			time.Sleep(time.Hour)
			wantLog(t, p, "type c1", "c1 not_started")
			a.OnProgramStatus(StateIdle)
			wantLog(t, p, "type c1", "c1 not_started", "type c2")
		})
	})
	t.Run("typing fails: not started, and the next message waits for a report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{deliverErr: errors.New("write deadline exceeded")}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			wantLog(t, p, "type c1", "c1 not_started")
			offer(t, a, "c2")
			time.Sleep(time.Hour)
			wantLog(t, p, "type c1", "c1 not_started")
			a.OnProgramStatus(StateIdle)
			wantLog(t, p, "type c1", "c1 not_started", "type c2", "c2 not_started")
		})
	})
	t.Run("the next message waits for a report after typing, even at rest", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			a.OnProgramStatus(StateWorking)
			a.OnProgramStatus(StateIdle) // the state is at rest, but this report came during typing
			p.hold <- struct{}{}
			wantLog(t, p, "type c1", "c1 started")
			offer(t, a, "c2")
			time.Sleep(time.Hour)
			wantLog(t, p, "type c1", "c1 started")
			a.OnProgramStatus(StateDone)
			wantLog(t, p, "type c1", "c1 started", "type c2")
		})
	})
	// A program can take a message and report nothing about it, as Claude Code
	// does for a turn that ends within a moment or for a local slash command
	// that opens a picker. Typing the next message could answer that picker,
	// so it waits for the program's next report.
	t.Run("no report after typing: not started after 5 s, and the next message waits for a report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateDone)
			offer(t, a, "c1")
			time.Sleep(5 * time.Second)
			wantLog(t, p, "type c1", "c1 not_started")
			offer(t, a, "c2")
			time.Sleep(time.Hour)
			wantLog(t, p, "type c1", "c1 not_started")
			a.OnProgramStatus(StateIdle)
			wantLog(t, p, "type c1", "c1 not_started", "type c2")
		})
	})
}

func TestDraftHoldsDeliveries(t *testing.T) {
	run := func(name string, f func(t *testing.T, a *Arbiter, p *program)) {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				a.OnProgramStatus(StateIdle)
				f(t, a, p)
			})
		})
	}
	run("60 s after the last key", func(t *testing.T, a *Arbiter, p *program) {
		a.Typed()
		offer(t, a, "c1")
		time.Sleep(40 * time.Second)
		a.Typed() // every key chunk restarts the wait
		time.Sleep(60*time.Second - time.Nanosecond)
		wantLog(t, p)
		time.Sleep(time.Nanosecond)
		wantLog(t, p, "type c1")
	})
	run("3 s after a chunk that ends with Enter or Ctrl+C", func(t *testing.T, a *Arbiter, p *program) {
		a.Typed()
		offer(t, a, "c1")
		time.Sleep(10 * time.Second)
		a.Typed()
		a.ClearDraft()
		time.Sleep(3*time.Second - time.Nanosecond)
		wantLog(t, p)
		time.Sleep(time.Nanosecond)
		wantLog(t, p, "type c1")
	})
	run("a key after Enter opens a new draft", func(t *testing.T, a *Arbiter, p *program) {
		a.Typed()
		a.ClearDraft()
		a.Typed()
		offer(t, a, "c1")
		time.Sleep(60*time.Second - time.Nanosecond)
		wantLog(t, p)
		time.Sleep(time.Nanosecond)
		wantLog(t, p, "type c1")
	})
}

func TestInterrupt(t *testing.T) {
	t.Run("refused at rest, in unknown and before the first report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			wantInterrupt(t, a, false)
			for _, s := range []ProgramState{StateIdle, StateDone, StateError, StateUnknown} {
				a.OnProgramStatus(s)
				wantInterrupt(t, a, false)
			}
			wantLog(t, p)
		})
	})
	for _, s := range []ProgramState{StateWorking, StateBlocked} {
		t.Run("once per report in "+s.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				a.OnProgramStatus(s)
				a.Typed() // a person's draft holds deliveries, not stops
				wantInterrupt(t, a, true)
				wantInterrupt(t, a, false)
				wantLog(t, p, "stop")
				a.OnProgramStatus(s) // a new report, even of the same state
				wantInterrupt(t, a, true)
				wantLog(t, p, "stop", "stop")
			})
		})
	}
	t.Run("again 90 s after the last stop without a report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateWorking)
			wantInterrupt(t, a, true)
			time.Sleep(90*time.Second - time.Nanosecond)
			wantInterrupt(t, a, false)
			time.Sleep(time.Nanosecond)
			wantInterrupt(t, a, true)
			wantLog(t, p, "stop", "stop")
		})
	})
	t.Run("waits for the delivery being typed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			a.OnProgramStatus(StateWorking) // the turn starts as the Enter lands
			var (
				sent bool
				err  error
				done = make(chan struct{})
			)
			go func() {
				defer close(done)
				sent, err = a.Interrupt(context.Background())
			}()
			wantLog(t, p, "type c1") // no stop inside the paste

			cancelled, cancel := context.WithCancel(t.Context())
			cancel()
			if sent, err := a.Interrupt(cancelled); sent || !errors.Is(err, context.Canceled) {
				t.Fatalf("Interrupt with a cancelled ctx = %v, %v; want false, context.Canceled", sent, err)
			}

			p.hold <- struct{}{}
			<-done
			if !sent || err != nil {
				t.Fatalf("Interrupt = %v, %v; want true, nil", sent, err)
			}
			synctest.Wait()
			// The outcome and the stop come from two goroutines, in either order.
			got := p.logged()
			slices.Sort(got[1:])
			if want := []string{"type c1", "c1 started", "stop"}; !slices.Equal(got, want) {
				t.Fatalf("log %q, want %q", got, want)
			}
		})
	})
	t.Run("decides on the state once the delivery is typed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			a.OnProgramStatus(StateWorking)
			var (
				sent bool
				err  error
				done = make(chan struct{})
			)
			go func() {
				defer close(done)
				sent, err = a.Interrupt(context.Background())
			}()
			synctest.Wait()
			a.OnProgramStatus(StateIdle) // the turn ended while the stop waited
			p.hold <- struct{}{}
			<-done
			if sent || err != nil {
				t.Fatalf("Interrupt = %v, %v; want false, nil", sent, err)
			}
			wantLog(t, p, "type c1", "c1 started")
		})
	})
	t.Run("a delivery waits for the stop key being typed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{stopHold: make(chan struct{})}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateWorking)
			var (
				sent bool
				err  error
				done = make(chan struct{})
			)
			go func() {
				defer close(done)
				sent, err = a.Interrupt(context.Background())
			}()
			synctest.Wait()
			a.OnProgramStatus(StateIdle) // the turn ends while the key is typed
			offer(t, a, "c1")            // a new send, after the stop
			wantLog(t, p, "stop")
			p.stopHold <- struct{}{}
			<-done
			if !sent || err != nil {
				t.Fatalf("Interrupt = %v, %v; want true, nil", sent, err)
			}
			wantLog(t, p, "stop", "type c1")
		})
	})
	// Every stop releases the held message, whether the key goes in or not,
	// so the message is not typed after the stop once its gates open.
	for _, tc := range []struct {
		name string
		sent bool                           // whether the stop that follows goes in
		hold func(t *testing.T, a *Arbiter) // leaves c1 held
	}{
		{"when the key goes in", true, func(t *testing.T, a *Arbiter) {
			a.OnProgramStatus(StateWorking)
			offer(t, a, "c1")
		}},
		{"when refused: a stop went in and no report came since", false, func(t *testing.T, a *Arbiter) {
			a.OnProgramStatus(StateWorking)
			wantInterrupt(t, a, true)
			offer(t, a, "c1")
		}},
		{"when refused before the first report", false, func(t *testing.T, a *Arbiter) {
			offer(t, a, "c1")
		}},
		{"when refused at rest, behind a person's draft", false, func(t *testing.T, a *Arbiter) {
			a.OnProgramStatus(StateIdle)
			a.Typed()
			offer(t, a, "c1")
		}},
		{"when refused at rest, before a report after the last delivery", false, func(t *testing.T, a *Arbiter) {
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c0")
			synctest.Sleep(5 * time.Second) // c0 not started; no report since it was typed
			offer(t, a, "c1")
		}},
	} {
		t.Run("drops the held message "+tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &program{}
				a := newArbiter(t, p)
				tc.hold(t, a)
				synctest.Wait()
				want := p.logged()
				wantInterrupt(t, a, tc.sent)
				if tc.sent {
					want = append(want, "stop")
				}
				want = append(want, "c1 dropped")
				a.OnProgramStatus(StateIdle) // the turn ends, or a report opens the gates
				time.Sleep(time.Hour)
				wantLog(t, p, want...)
				offer(t, a, "c1") // never typed, so it is new when offered again
				wantLog(t, p, append(want, "type c1")...)
			})
		})
	}
	t.Run("returns the stop key's error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{stopErr: errors.New("pty closed")}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateWorking)
			if sent, err := a.Interrupt(t.Context()); sent || !errors.Is(err, p.stopErr) {
				t.Fatalf("Interrupt = %v, %v; want false, %v", sent, err, p.stopErr)
			}
		})
	})
}

func TestClose(t *testing.T) {
	t.Run("drops the held message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateWorking)
			offer(t, a, "c1")
			a.Close()
			if got, want := p.logged(), []string{"c1 dropped"}; !slices.Equal(got, want) {
				t.Fatalf("log right after Close %q, want %q", got, want)
			}
		})
	})
	t.Run("cancels typing and waits for it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{hold: make(chan struct{})} // typing ends only by cancellation
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			synctest.Wait()
			a.Close()
			if got, want := p.logged(), []string{"type c1", "c1 not_started"}; !slices.Equal(got, want) {
				t.Fatalf("log right after Close %q, want %q", got, want)
			}
		})
	})
	t.Run("a delivery that finishes after Close is not started", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			finish := make(chan struct{})
			var got []string
			a := New(Config{
				Deliver: func(context.Context, Message) error {
					<-finish // ignores the cancellation and types to the end
					return nil
				},
				Interrupt: func(context.Context) error { return nil },
				Resolved:  func(id string, o Outcome) { got = append(got, id+" "+outcomeNames[o]) },
			})
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			closed := make(chan struct{})
			go func() {
				defer close(closed)
				a.Close()
			}()
			synctest.Wait() // Close waits for Deliver
			finish <- struct{}{}
			<-closed
			if want := []string{"c1 not_started"}; !slices.Equal(got, want) {
				t.Fatalf("resolved %q by the time Close returned, want %q", got, want)
			}
		})
	})
	t.Run("ends an open outcome", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateIdle)
			offer(t, a, "c1")
			wantLog(t, p, "type c1")
			a.Close()
			if got, want := p.logged(), []string{"type c1", "c1 not_started"}; !slices.Equal(got, want) {
				t.Fatalf("log right after Close %q, want %q", got, want)
			}
		})
	})
	t.Run("then refuses messages and stops", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &program{}
			a := newArbiter(t, p)
			a.OnProgramStatus(StateWorking)
			a.Close()
			if ok, err := a.Offer("c1", "x"); ok || !errors.Is(err, ErrClosed) {
				t.Fatalf("Offer after Close = %v, %v; want false, ErrClosed", ok, err)
			}
			if sent, err := a.Interrupt(t.Context()); sent || !errors.Is(err, ErrClosed) {
				t.Fatalf("Interrupt after Close = %v, %v; want false, ErrClosed", sent, err)
			}
			a.OnProgramStatus(StateIdle)
			a.Typed()
			a.ClearDraft()
			a.Close()
			wantLog(t, p)
		})
	})
}

// TestResolvedMayOfferTheNextMessage has every path that resolves a message
// call back into the arbiter, as a caller's queue does when it offers its next
// message from the callback.
func TestResolvedMayOfferTheNextMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &program{hold: make(chan struct{})}
		a := newArbiter(t, p)
		next := 2
		p.onResolved = func(string, Outcome) {
			p.mu.Lock()
			id := fmt.Sprintf("c%d", next)
			next++
			p.mu.Unlock()
			p.record("offer " + id)
			if ok, err := a.Offer(id, "text of "+id); !ok || err != nil {
				p.record(fmt.Sprintf("refused: %v, %v", ok, err))
			}
		}
		a.OnProgramStatus(StateIdle)
		offer(t, a, "c1")
		a.OnProgramStatus(StateWorking)
		p.hold <- struct{}{} // c1 started as typing ends; c2 is held
		synctest.Wait()
		wantInterrupt(t, a, true)    // c2 dropped; c3 is held
		a.OnProgramStatus(StateDone) // c3 is typed
		p.hold <- struct{}{}
		synctest.Sleep(5 * time.Second) // c3 not started at its 5 s mark; c4 waits for a report
		a.OnProgramStatus(StateIdle)    // c4 is typed
		p.hold <- struct{}{}
		synctest.Wait()
		a.OnProgramStatus(StateIdle) // c4 not started; c5 is typed at once
		synctest.Wait()
		a.Close() // c5's typing is cancelled; c6 is refused
		wantLog(t, p,
			"type c1", "c1 started", "offer c2",
			"stop", "c2 dropped", "offer c3",
			"type c3", "c3 not_started", "offer c4",
			"type c4", "c4 not_started", "offer c5", "type c5",
			"c5 not_started", "offer c6", "refused: false, arbiter: closed",
		)
	})
}

func TestProgramStateMarshalsByName(t *testing.T) {
	got, err := json.Marshal([]ProgramState{StateUnknown, StateIdle, StateWorking, StateDone, StateBlocked, StateError, ProgramState(42)})
	if err != nil {
		t.Fatal(err)
	}
	if want := `["unknown","idle","working","done","blocked","error","ProgramState(42)"]`; string(got) != want {
		t.Fatalf("JSON %s, want %s", got, want)
	}
}

// TestConcurrentUse drives every entry point from several goroutines at once,
// behind a caller's queue like the console's, and checks that Deliver and
// Interrupt never overlap, that each message is typed once, and that every
// accepted message resolves exactly once: Dropped when it was not typed,
// Started or NotStarted when it was.
func TestConcurrentUse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const messages = 200
		var (
			a        *Arbiter
			inSlot   atomic.Int32
			overlap  atomic.Bool
			mu       sync.Mutex
			typed    = make(map[string]int)
			accepted = make(map[string]int)
			outcomes = make(map[string][]Outcome)
		)
		enter := func() (leave func()) {
			if inSlot.Add(1) > 1 {
				overlap.Store(true)
			}
			return func() { inSlot.Add(-1) }
		}
		a = New(Config{
			Deliver: func(_ context.Context, m Message) error {
				defer enter()()
				mu.Lock()
				typed[m.CommandID]++
				mu.Unlock()
				if rand.IntN(2) == 0 {
					a.OnProgramStatus(StateWorking) // the turn starts as the Enter lands
				}
				time.Sleep(rand.N(300 * time.Millisecond))
				if rand.IntN(8) == 0 {
					return errors.New("write deadline exceeded")
				}
				return nil
			},
			Interrupt: func(context.Context) error {
				defer enter()()
				time.Sleep(time.Millisecond)
				return nil
			},
			Resolved: func(id string, o Outcome) {
				mu.Lock()
				defer mu.Unlock()
				outcomes[id] = append(outcomes[id], o)
			},
		})

		done := make(chan struct{})
		var noise sync.WaitGroup
		every := func(gap time.Duration, f func()) {
			noise.Go(func() {
				for {
					select {
					case <-done:
						return
					case <-time.After(rand.N(gap)):
						f()
					}
				}
			})
		}
		states := []ProgramState{StateUnknown, StateIdle, StateWorking, StateDone, StateBlocked, StateError}
		every(200*time.Millisecond, func() { a.OnProgramStatus(states[rand.IntN(len(states))]) })
		every(time.Second, func() { a.OnProgramStatus(StateIdle) })
		every(2*time.Minute, func() {
			a.Typed()
			if rand.IntN(2) == 0 {
				a.ClearDraft()
			}
		})
		every(time.Second, func() {
			if _, err := a.Interrupt(context.Background()); err != nil {
				t.Errorf("Interrupt = %v", err)
			}
		})

		// The caller's queue offers its head until the head is typed, and
		// keeps a dropped head to offer again.
		for i := 0; i < messages; {
			id := fmt.Sprintf("m%03d", i)
			ok, err := a.Offer(id, id)
			if err != nil && !errors.Is(err, ErrBusy) {
				t.Errorf("Offer(%s) = %v", id, err)
			}
			mu.Lock()
			if ok {
				accepted[id]++
			}
			if typed[id] > 0 {
				i++
			}
			mu.Unlock()
			time.Sleep(rand.N(100 * time.Millisecond))
		}
		close(done)
		noise.Wait()
		a.OnProgramStatus(StateIdle) // decides the last outcome, unless it is still being typed
		a.Close()

		if overlap.Load() {
			t.Error("Deliver and Interrupt overlapped")
		}
		mu.Lock()
		defer mu.Unlock()
		for i := range messages {
			id := fmt.Sprintf("m%03d", i)
			dropped := 0
			for _, o := range outcomes[id] {
				if o == Dropped {
					dropped++
				}
			}
			if typed[id] != 1 || len(outcomes[id]) != accepted[id] || dropped != accepted[id]-1 {
				t.Errorf("%s: accepted %d times, typed %d times, resolved %v", id, accepted[id], typed[id], outcomes[id])
			}
		}
	})
}
