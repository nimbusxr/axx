// SPDX-License-Identifier: Apache-2.0

package filelock

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestLockWaitsForAnotherProcess holds the lock in a child process (this test
// binary, re-run as the holder) and checks that Lock waits for it, says so,
// and gets the lock once the holder exits.
func TestLockWaitsForAnotherProcess(t *testing.T) {
	if path := os.Getenv("FILELOCK_HOLD"); path != "" {
		unlock, err := Lock(context.Background(), path, nil)
		if err != nil {
			os.Exit(2)
		}
		_ = os.WriteFile(path+".held", nil, 0o644)
		hold := 700 * time.Millisecond
		if d, err := time.ParseDuration(os.Getenv("FILELOCK_HOLD_FOR")); err == nil {
			hold = d
		}
		time.Sleep(hold)
		unlock()
		os.Exit(0)
	}
	path := filepath.Join(t.TempDir(), "sub", "build.lock")
	holder := exec.Command(os.Args[0], "-test.run=^TestLockWaitsForAnotherProcess$")
	holder.Env = append(os.Environ(), "FILELOCK_HOLD="+path)
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Wait() }()
	for deadline := time.Now().Add(10 * time.Second); ; {
		if _, err := os.Stat(path + ".held"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the holder never took the lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
	waited := false
	start := time.Now()
	unlock, err := Lock(context.Background(), path, func() { waited = true })
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if !waited {
		t.Error("Lock did not say it was waiting for the holder")
	}
	if time.Since(start) < 200*time.Millisecond {
		t.Errorf("Lock returned after %s, while the holder still held it", time.Since(start))
	}
}

func TestLockGivesUpWhenTheContextEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build.lock")
	unlock, err := Lock(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	// A second lock in this process is refused on Windows and by flock on
	// another descriptor alike, so it waits until the context ends.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := Lock(ctx, path, nil); err == nil {
		t.Fatal("got a second lock while the first was held")
	}
}

func TestUnlockLetsTheNextOneIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build.lock")
	unlock, err := Lock(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	again, err := Lock(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestTryLockSaysWhenItIsHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device.lock")
	unlock, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Fatalf("first TryLock: %v %v", ok, err)
	}
	if _, ok, err := TryLock(path); err != nil || ok {
		t.Fatalf("second TryLock while held: %v %v", ok, err)
	}
	unlock()
	again, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Fatalf("TryLock after unlock: %v %v", ok, err)
	}
	again()
}

// Held tells a lock by its file: held by this process or another, whichever
// it is, and by none once its holder has gone, however it went.
func TestHeldSaysWhetherAProcessHoldsTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run", "up.lock")
	if held, err := Held(path); err != nil || held {
		t.Fatalf("a file that is not there: %v %v", held, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Held made the file: %v", err)
	}
	unlock, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Fatalf("TryLock: %v %v", ok, err)
	}
	for range 2 { // one look leaves nothing the next one meets
		if held, err := Held(path); err != nil || !held {
			t.Fatalf("while held: %v %v", held, err)
		}
	}
	unlock()
	if held, err := Held(path); err != nil || held {
		t.Fatalf("after unlock: %v %v", held, err)
	}
	// Looking at it took nothing: the next one locks it.
	again, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Fatalf("TryLock after Held: %v %v", ok, err)
	}
	again()

	// Another process's, which is killed while it holds it.
	holder := exec.Command(os.Args[0], "-test.run=^TestLockWaitsForAnotherProcess$")
	holder.Env = append(os.Environ(), "FILELOCK_HOLD="+path, "FILELOCK_HOLD_FOR=1m")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(path + ".held"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = holder.Process.Kill()
			t.Fatal("the holder never took the lock")
		}
	}
	if held, err := Held(path); err != nil || !held {
		t.Errorf("while another process holds it: %v %v", held, err)
	}
	_ = holder.Process.Kill()
	_ = holder.Wait()
	if held, err := Held(path); err != nil || held {
		t.Errorf("after its holder was killed: %v %v", held, err)
	}
}

// Waiters have the lock in the order they asked for it; the ticket of a
// waiter that ended is passed over and removed, and so are the others' once
// they have the lock.
func TestLockInOrderServesTheWaitersInTheOrderTheyAsked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "turn.lock")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	unlock, err := LockInOrder(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A waiter that ended before its turn left the oldest ticket, held by no one.
	if err := os.WriteFile(filepath.Join(path+".queue", fmt.Sprintf("%020d-%010d", 1, 1)), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	order := make(chan int, 3)
	for i := range 3 {
		asked := make(chan struct{})
		go func() {
			release, err := LockInOrder(ctx, path, func() { close(asked) })
			if err != nil {
				t.Error(err)
				order <- -1
				select { // an ask that failed before it waited lets the next one ask
				case <-asked:
				default:
					close(asked)
				}
				return
			}
			order <- i
			time.Sleep(50 * time.Millisecond)
			release()
		}()
		<-asked // it waits before the next one asks
	}
	unlock()
	for want := range 3 {
		if got, ok := <-order; !ok || got != want {
			t.Fatalf("waiter %d had the lock in turn %d", got, want)
		}
	}
	if entries, err := os.ReadDir(path + ".queue"); err != nil || len(entries) != 0 {
		t.Errorf("tickets left: %v %v", entries, err)
	}
}

// Asks of one process at the same time, which a coarse clock gives them
// (Windows'), each have a place in the queue, in the order they asked.
func TestAsksAtTheSameTimeEachHaveTheirPlace(t *testing.T) {
	at := time.Now()
	now = func() time.Time { return at }
	t.Cleanup(func() { now = time.Now })
	path := filepath.Join(t.TempDir(), "turn.lock")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	unlock, err := LockInOrder(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	order := make(chan int, 2)
	for i := range 2 {
		asked := make(chan struct{})
		go func() {
			release, err := LockInOrder(ctx, path, func() { close(asked) })
			if err != nil {
				t.Error(err)
				order <- -1
				select { // an ask that failed before it waited lets the next one ask
				case <-asked:
				default:
					close(asked)
				}
				return
			}
			order <- i
			release()
		}()
		<-asked
	}
	unlock()
	for want := range 2 {
		if got := <-order; got != want {
			t.Fatalf("waiter %d had the lock in turn %d", got, want)
		}
	}
}
