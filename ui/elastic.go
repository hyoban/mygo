package ui

import (
	"math"
	"time"
)

// Scroll containers and lists in the windows of macOS scroll as AppKit's
// scroll views do: a touchpad pulls them past the ends of their content,
// which spring back as the fingers let go, and their bars show as overlay
// scrollers, a moment after the content scrolled and while the pointer is
// on a track, rather than while it is over the container. A window of
// another system has none of it (engine.elastic is nil).

// scroller is what elastic scrolling does for the engine, behind an
// interface so that the other systems' windows link none of it.
type scroller interface {
	// takes reports whether a touchpad's dx, dy pulls on id: it scrolls
	// that way, its content overflowing it.
	takes(id nodeID, dx, dy float32) bool
	// pull scrolls id by a touchpad's dx, dy, and past its ends; momentum
	// tells that the fingers left it going.
	pull(id nodeID, dx, dy float32, momentum bool)
	// release springs back what the fingers pulled, as they let go.
	release()
	// moved tells that id, whose bars paint, is scrolled to x, y.
	moved(id nodeID, x, y float64)
	// bars returns how much of id's bars shows, 0 for none to all at 1.
	bars(id nodeID) float32
	// showBars says whether the desktop asks for bars that always show.
	showBars(always bool)
}

// barsLinger is how long overlay scroll bars show after the content
// scrolled, and barsFade how long they take to go.
const barsLinger, barsFade = 700 * time.Millisecond, 250 * time.Millisecond

// elastic is the scroller of macOS's windows.
type elastic struct {
	e      *engine
	list   map[nodeID]*pulled
	loop   *FrameLoop
	always bool
}

// pulled is how far a touchpad pulled a container's content past its ends,
// along x and y: raw how far the fingers went past them, over how far it
// shows, and v its speed as it springs back. Positive is past the right
// and the bottom.
type pulled struct {
	gen          uint32
	raw, over, v [2]float32
	// released tells that it springs back, and spent that the momentum
	// the fingers left does nothing more, until they scroll again.
	released, spent bool
	// x and y are where the bars last showed the content, known once
	// they did, and scrolled when it last moved.
	x, y     float64
	known    bool
	scrolled time.Time
	cancel   func()
	fading   bool
}

func newElastic(e *engine) *elastic {
	s := &elastic{e: e, list: map[nodeID]*pulled{}}
	s.loop = newFrameLoop(e, s.tick)
	return s
}

// of returns what is known of id, nil for nothing.
func (s *elastic) of(id nodeID) *pulled {
	o := s.list[id]
	if o != nil && !s.e.alive(id, o.gen) {
		s.drop(id, o)
		return nil
	}
	return o
}

func (s *elastic) drop(id nodeID, o *pulled) {
	if o.cancel != nil {
		o.cancel()
	}
	delete(s.list, id)
}

// make returns what is known of id, from now on if nothing was.
func (s *elastic) make(id nodeID) *pulled {
	o := s.of(id)
	if o == nil {
		for id, o := range s.list {
			if !s.e.alive(id, o.gen) {
				s.drop(id, o)
			}
		}
		o = &pulled{gen: s.e.n(id).gen}
		s.list[id] = o
	}
	return o
}

// scrollable reports whether id scrolls along axis, 0 sideways, its
// content overflowing it.
func (s *elastic) scrollable(id nodeID, axis int) bool {
	e := s.e
	x, n := e.x(id), e.n(id)
	if x.virt != nil {
		if axis == 0 || x.appScroll {
			return false
		}
		_, total, view := x.virt.bar()
		return total > view+0.5
	}
	sx, sy := e.style(id).scrolls()
	if axis == 0 {
		return sx && x.contentW > n.w+0.5
	}
	return sy && x.contentH > n.h+0.5
}

func (s *elastic) takes(id nodeID, dx, dy float32) bool {
	if abs32(dy) >= abs32(dx) {
		return s.scrollable(id, 1)
	}
	return s.scrollable(id, 0)
}

func (s *elastic) dim(id nodeID, axis int) float32 {
	if axis == 0 {
		return s.e.n(id).w
	}
	return s.e.n(id).h
}

// unband returns the pull that shows as over: rubberband's inverse.
func unband(over, dim float32) float32 {
	a := abs32(over)
	if dim <= 0 || a >= dim {
		return 0
	}
	const c = 0.55
	r := (1/(1-a/dim) - 1) * dim / c
	if over < 0 {
		return -r
	}
	return r
}

// pull scrolls id. A momentum reaching an end bounces off it; one going
// on after the fingers let go of a pull goes nowhere, as in AppKit.
func (s *elastic) pull(id nodeID, dx, dy float32, momentum bool) {
	e := s.e
	o := s.make(id)
	if momentum && (o.released || o.spent) {
		return
	}
	if !momentum {
		o.spent = false
	}
	if o.released {
		// The fingers take hold of it again, where it shows.
		for axis := range o.over {
			o.raw[axis], o.v[axis] = unband(o.over[axis], s.dim(id, axis)), 0
		}
		o.released = false
	}
	e.stopWheel(id)
	for axis, d := range [2]float32{dx, dy} {
		if d != 0 && s.scrollable(id, axis) {
			o.raw[axis] = s.along(id, axis, o.raw[axis], d)
		}
	}
	if e.snap != nil {
		e.snap.scrolled(id)
	}
	if momentum && o.raw != ([2]float32{}) {
		// Thrown at an end: off it, as fast as it came, and back.
		const frame = 1.0 / 60
		o.v = [2]float32{o.raw[0] / frame * 0.5, o.raw[1] / frame * 0.5}
		o.raw, o.over = [2]float32{}, [2]float32{}
		o.released, o.spent = true, true
		s.loop.Start()
		return
	}
	for axis := range o.over {
		o.over[axis] = rubberband(o.raw[axis], s.dim(id, axis))
	}
	s.show(id, o)
}

// along scrolls id along axis by d, and returns how far past its ends it
// is pulled then, as it was by raw: a pull goes back before the content
// scrolls.
func (s *elastic) along(id nodeID, axis int, raw, d float32) float32 {
	if raw != 0 {
		d += raw
		if d != 0 && (d < 0) == (raw < 0) {
			return d
		}
		if d == 0 {
			return 0
		}
	}
	e := s.e
	x, n := e.x(id), e.n(id)
	if x.virt != nil {
		off, _, _ := x.virt.bar()
		fn, moved := x.onScroll, false
		e.handle(func() { moved = fn(0, d) })
		if !moved {
			return d // at the end it goes to
		}
		// The offsets are estimates, which fall as the items change and
		// the heights known go: they don't tell the end, which the rows
		// placed next do, for the next pull. The top alone is known.
		now, _, _ := x.virt.bar()
		if d > 0 || now > 0.5 {
			return 0
		}
		left := d - float32(now-off)
		if left > -0.01 {
			return 0
		}
		return left
	}
	if axis == 0 {
		from := x.scrollX
		e.scrollBy(id, d, 0)
		d -= x.scrollX - from
		if d < 0 && x.scrollX > 0 || d > 0 && x.scrollX < x.contentW-n.w {
			return 0
		}
	} else {
		from := x.scrollY
		e.scrollBy(id, 0, d)
		d -= x.scrollY - from
		if d < 0 && x.scrollY > 0 || d > 0 && x.scrollY < x.contentH-n.h {
			return 0
		}
	}
	if abs32(d) < 0.01 {
		return 0
	}
	return d
}

// show moves what id holds to where o has it.
func (s *elastic) show(id nodeID, o *pulled) {
	e := s.e
	x := e.x(id)
	if x.overX == o.over[0] && x.overY == o.over[1] {
		return
	}
	x.overX, x.overY = o.over[0], o.over[1]
	e.moved++
	e.mark(id, dirtyPaint|dirtyAccess)
}

func (s *elastic) release() {
	for _, o := range s.list {
		if !o.released && o.over != ([2]float32{}) {
			o.raw, o.v, o.released, o.spent = [2]float32{}, [2]float32{}, true, true
			s.loop.Start()
		}
	}
}

// tick springs back what was let go of and fades the bars, and reports
// whether something still moves.
func (s *elastic) tick(f Frame) bool {
	going := false
	dt := min(float32(f.Delta.Seconds()), 0.05)
	for id := range s.list {
		o := s.of(id)
		if o == nil {
			continue
		}
		if o.released {
			moves := false
			for axis := range o.over {
				o.over[axis], o.v[axis] = springHome(o.over[axis], o.v[axis], dt)
				moves = moves || o.over[axis] != 0 || o.v[axis] != 0
			}
			s.show(id, o)
			o.released = moves
			going = going || moves
		}
		if o.fading {
			s.e.mark(id, dirtyPaint)
			if o.fading = f.Now.Sub(o.scrolled) < barsLinger+barsFade; o.fading {
				going = true
			}
		}
	}
	return going
}

// springHome moves x, going at v, toward 0 by dt seconds, critically
// damped.
func springHome(x, v, dt float32) (float32, float32) {
	const w = springOmega
	b := v + w*x
	k := float32(math.Exp(float64(-w * dt)))
	nx, nv := (x+b*dt)*k, (b-w*(x+b*dt))*k
	if abs32(nx) < 0.1 && abs32(nv) < 5 {
		return 0, 0
	}
	return nx, nv
}

func (s *elastic) moved(id nodeID, x, y float64) {
	o := s.make(id)
	if !o.known {
		o.x, o.y, o.known = x, y, true
	}
	if o.x == x && o.y == y && o.over == ([2]float32{}) {
		return
	}
	o.x, o.y, o.scrolled, o.fading = x, y, s.e.time(), false
	if o.cancel != nil {
		o.cancel()
	}
	o.cancel = s.e.schedule(barsLinger, func() {
		o.cancel, o.fading = nil, true
		s.loop.Start()
	})
}

func (s *elastic) bars(id nodeID) float32 {
	e := s.e
	if s.always || e.barOver == id && e.barOverAxis != 0 || e.barDrag.id == id {
		return 1
	}
	o := s.of(id)
	if o == nil || o.scrolled.IsZero() {
		return 0
	}
	since := e.time().Sub(o.scrolled)
	if since <= barsLinger {
		return 1
	}
	return max(1-float32(since-barsLinger)/float32(barsFade), 0)
}

func (s *elastic) showBars(always bool) {
	if s.always != always {
		s.always = always
		s.e.markTree(s.e.root, dirtyPaint)
	}
}
