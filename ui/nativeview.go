package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
)

// Views of the system's that elements show (SourceList, NativeCheckbox,
// NativeSearchField and the like): they show as web views do, through a
// hole in the window's content, under what paints after it (webview.go).

// systemViews is the side of a window's host that shows views of the
// system's, nil where the platform has none.
type systemViews interface {
	nativeViews() platform.NativeViewSurface
}

func (h *windowHost) nativeViews() platform.NativeViewSurface {
	s, _ := h.conn.Surface.(platform.NativeViewSurface)
	return s
}

// systemSurface returns where the window shows views of the system's, nil
// for nowhere.
func (e *engine) systemSurface() platform.NativeViewSurface {
	if h, ok := e.host.(systemViews); ok {
		return h.nativeViews()
	}
	return nil
}

// showSystem makes the element id show v, which it closes as it goes. The
// element takes the focus, with which v has the keyboard.
func (e *engine) showSystem(id nodeID, v platform.NativeView) *webElem {
	w := e.webs()
	we := &webElem{id: id, gen: e.n(id).gen, sys: v, opacity: 1}
	w.add(we)
	x := e.x(id)
	gone := x.gone
	x.gone = func() {
		gone()
		v.Close()
	}
	if w.followed {
		return we
	}
	w.followed = true
	e.focusMoved = append(e.focusMoved, func(from, to nodeID) {
		old, next := w.systemOf(from), w.systemOf(to)
		switch {
		case next != nil:
			if !next.HasFocus() {
				next.Focus()
			}
		case old != nil && to != 0:
			old.Blur()
		}
	})
	return we
}

// systemOf returns the system's view the element id shows, nil for none.
func (w *webViews) systemOf(id nodeID) platform.NativeView {
	if x := w.e.ext[id]; id != 0 && x != nil {
		if we, ok := x.widget.(*webElem); ok && we.sys != nil && w.e.alive(we.id, we.gen) {
			return we.sys
		}
	}
	return nil
}

// placeSystem tells the window where the frame shows the system's views,
// unless it is where the last one did.
func (w *webViews) placeSystem(list []platform.NativeViewPlacement) {
	if slices.EqualFunc(list, w.system, func(a, b platform.NativeViewPlacement) bool {
		return a.View == b.View && a.Frame == b.Frame && a.Clip == b.Clip && slices.Equal(a.Covers, b.Covers)
	}) {
		return
	}
	w.system = list
	if s := w.e.systemSurface(); s != nil {
		s.PlaceNativeViews(list)
	}
}

// tabFrom moves the focus on from the element id, whose system's view Tab
// left, or Shift+Tab where back.
func (e *engine) tabFrom(id nodeID, gen uint32, back bool) {
	if e.alive(id, gen) {
		e.handle(func() {
			e.setFocus(id, false)
			e.moveFocus(back)
		})
	}
}
