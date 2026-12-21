package editor

import (
	"testing"

	"github.com/egoist/mygo/internal/reactive"
)

// Prepare compares the texts without the effect running following them.
func TestDiffPrepareFollowsNothing(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("a\nc\n")}
	runs := 0
	o := reactive.NewRoot()
	defer o.Dispose()
	o.Run(func() {
		reactive.NewEffect(func() {
			runs++
			d.Prepare()
		})
	})
	d.New.Set("a\nd\n")
	if runs != 1 {
		t.Errorf("the effect ran %d times, want once: Prepare followed the texts", runs)
	}
	if added, deleted := d.Stats(); added != 1 || deleted != 1 {
		t.Errorf("stats +%d −%d after Prepare, want +1 −1", added, deleted)
	}
}

// Prepare off the main thread, as an app diffs a file before showing it,
// leaves the graph the main thread runs alone (go test -race).
func TestDiffPrepareOffMainThread(t *testing.T) {
	s := reactive.NewSignal(0)
	o := reactive.NewRoot()
	defer o.Dispose()
	o.Run(func() { reactive.NewEffect(func() { s.Get() }) })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 50 {
			d := &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("a\nc\n")}
			if i%2 == 0 {
				d.New.Set("x\n")
			}
			d.Prepare()
		}
	}()
	for i := range 1000 {
		s.Set(i + 1)
	}
	<-done
}
