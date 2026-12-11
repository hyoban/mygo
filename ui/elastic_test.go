package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// elasticTester is a tester of a container 200 DIPs tall scrolling 1000
// DIPs, as AppKit's scroll views do, and top tells where its first box
// shows.
func elasticTester(t *testing.T, view func()) (tt *Tester, top func() float32) {
	t.Helper()
	if view == nil {
		view = func() {
			Column().Style(style.Size(200, 200), style.Overflow(style.Scroll)).Children(func() {
				Box().Label("top").Style(style.Height(20), style.NoShrink(true))
				Box().Style(style.Height(980), style.NoShrink(true))
			})
		}
	}
	tt = NewTester(view, 200, 200)
	tt.e.elastic = newElastic(tt.e)
	tt.Frame()
	return tt, func() float32 {
		r, ok := tt.Find("top")
		if !ok {
			t.Fatal("the first box is gone")
		}
		return r.Y
	}
}

func TestRubberBand(t *testing.T) {
	tt, top := elasticTester(t, nil)
	p := Point{100, 100}
	// Past the top: the content follows less and less far.
	tt.Scroll(p, 0, -100)
	pulled := top()
	if pulled <= 0 || pulled >= 100 {
		t.Fatalf("pulled 100 past the top, the content moved %v", pulled)
	}
	tt.Scroll(p, 0, -100)
	if more := top(); more <= pulled || more-pulled >= pulled {
		t.Errorf("pulled 100 more, the content went from %v to %v", pulled, more)
	}
	// Back: the pull gives way before the content scrolls.
	tt.Scroll(p, 0, 150)
	if top() <= 0 {
		t.Errorf("pushed back 150 of a pull of 200, the content is at %v", top())
	}
	tt.Scroll(p, 0, 100)
	if top() != -50 {
		t.Errorf("pushed back 50 past the pull, the content is at %v, not -50", top())
	}
	// Let go past the end, the content springs back to it, and the
	// momentum after does not move it.
	tt.Scroll(p, 0, 2000)
	const end = -800 // the content's 1000 DIPs, less the container's 200
	if top() >= end {
		t.Fatalf("pulled past the end, the content stayed at %v", top())
	}
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, Precise: true, ScrollEnded: true})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: 30, Precise: true, Momentum: true})
	tt.Advance(2 * time.Second)
	if top() != end {
		t.Errorf("let go, the content is at %v, not back at the end at %v", top(), end)
	}
}

func TestRubberBandMomentumBounces(t *testing.T) {
	tt, top := elasticTester(t, nil)
	// Thrown at the top: off it, then back.
	tt.MoveTo(Point{100, 100})
	throw := platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: -40, Precise: true, Momentum: true}
	tt.pev(throw)
	tt.Advance(50 * time.Millisecond)
	if top() <= 0 {
		t.Errorf("thrown at the top, the content did not bounce off it: %v", top())
	}
	tt.Advance(2 * time.Second)
	if top() != 0 {
		t.Errorf("the bounce came back to %v, not the top", top())
	}
	// What is left of the momentum bounces no second time.
	tt.pev(throw)
	tt.Advance(50 * time.Millisecond)
	if top() != 0 {
		t.Errorf("the same momentum bounced again, to %v", top())
	}
}

func TestRubberBandList(t *testing.T) {
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	tt, top := elasticTester(t, func() {
		List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			b := Box().Style(style.Height(20))
			if i == 0 {
				b.Label("top")
			}
		}).Style(style.Size(200, 200))
	})
	p := Point{100, 100}
	tt.Scroll(p, 0, 30)
	if top() != -30 {
		t.Fatalf("scrolled 30, the list is at %v", top())
	}
	tt.Scroll(p, 0, -30)
	tt.Scroll(p, 0, -100)
	if y := top(); y <= 0 || y >= 100 {
		t.Errorf("pulled 100 past the top, the list is at %v", y)
	}
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, Precise: true, ScrollEnded: true})
	tt.Advance(2 * time.Second)
	if top() != 0 {
		t.Errorf("let go, the list is at %v, not the top", top())
	}
}

// Items given again clear the heights the list knows, in the middle of a
// touchpad's scroll: the offset they put it at falls, which is not its end.
func TestRubberBandListItemsChange(t *testing.T) {
	items := make([]int, 10)
	for i := range items {
		items[i] = i
	}
	again := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(func() []int { again.Get(); return slices.Clone(items) }, func(i int) int { return i }, func(i int, _ ListRow) {
			Box().Style(style.Height(float32(30 + i%2*1000)))
		}).Style(style.Size(200, 200))
	}, 200, 200)
	tt.e.elastic = newElastic(tt.e)
	tt.Frame()
	over := func() float32 { return tt.e.x(l.id).overY }
	scroll := func(dy float64) {
		tt.pev(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: dy, Precise: true})
		tt.Frame()
	}
	for i := 0; !l.v.atEnd; i++ {
		if i == 500 {
			t.Fatalf("the list stopped in row %d", l.v.anchor)
		}
		again.Set(i + 1)
		scroll(40)
		if over() != 0 && !l.v.atEnd {
			t.Fatalf("pulled by %v in row %d, short of the end", over(), l.v.anchor)
		}
	}
	scroll(40)
	if over() <= 0 {
		t.Error("the list is not pulled past its end")
	}
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, Precise: true, ScrollEnded: true})
	tt.Advance(2 * time.Second)
	if over() != 0 || !l.v.atEnd {
		t.Errorf("let go, the list is pulled by %v, at its end %v", over(), l.v.atEnd)
	}
	for i := 0; l.v.anchor > 0 || l.v.off > 0; i++ {
		if i == 500 {
			t.Fatalf("the list stopped in row %d on its way up", l.v.anchor)
		}
		again.Set(-i - 1)
		scroll(-40)
		if over() != 0 && (l.v.anchor > 0 || l.v.off > 0) {
			t.Fatalf("pulled by %v in row %d, short of the top", over(), l.v.anchor)
		}
	}
}

func TestOverlayScrollBars(t *testing.T) {
	var el Element
	tt, _ := elasticTester(t, func() {
		el = Column().Style(style.Size(200, 200), style.Overflow(style.Scroll)).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	})
	shown := func() bool { return tt.e.barsShown(el.id, tt.e.x(el.id)) }
	tt.MoveTo(Point{100, 100})
	if shown() {
		t.Error("the bars show with the pointer over the container, which did not scroll")
	}
	tt.Scroll(Point{100, 100}, 0, 50)
	if !shown() {
		t.Error("the bars do not show as the content scrolls")
	}
	tt.Advance(2 * time.Second)
	if shown() {
		t.Error("the bars still show long after the content stopped")
	}
	// On the track, they show.
	tt.MoveTo(Point{197, 100})
	if !shown() {
		t.Error("the bars do not show with the pointer on the track")
	}
	tt.MoveTo(Point{100, 100})
	if shown() {
		t.Error("the bars stay once the pointer left the track")
	}
	tt.e.elastic.showBars(true)
	tt.Frame()
	if !shown() {
		t.Error("the bars do not show where the desktop asks for them always")
	}
}
