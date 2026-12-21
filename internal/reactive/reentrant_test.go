package reactive

import "testing"

// A cleanup that writes, as an owner is disposed outside a batch, runs
// what the write woke once the disposal ends, not in the middle of it:
// an effect it wakes that disposes the same owner again finds it gone.
func TestCleanupWriteDuringDisposeDisposesOnce(t *testing.T) {
	s := NewSignal(0)
	o := NewRoot()
	var cleaned int
	o.Run(func() {
		NewEffect(func() {})
		NewEffect(func() {
			OnCleanup(func() {
				cleaned++
				s.Set(s.Peek() + 1)
			})
		})
		NewEffect(func() {})
	})
	stop := NewRoot()
	stop.Run(func() {
		NewEffect(func() {
			if s.Get() > 0 {
				o.Dispose()
			}
		})
	})
	o.Dispose()
	if cleaned != 1 {
		t.Errorf("the cleanup ran %d times, want 1", cleaned)
	}
	stop.Dispose()
}
