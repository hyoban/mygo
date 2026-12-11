package ui

import (
	"strings"

	"github.com/egoist/mygo/internal/platform"
)

// textServices gives the system's services of text the engine's: those
// of macOS's Services menu and Writing Tools.
type textServices struct{ e *engine }

var _ platform.TextServices = textServices{}

// TextServices gives the system's services of text, as macOS's Services
// menu and Writing Tools, the text fn returns while the element has the
// keyboard focus: what an element drawing its own text, as a code view
// that is read only, has selected. A text input, a text input client and
// selectable text give theirs without it.
func (el Element) TextServices(fn func() string) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).serviced = fn
	}
	return el
}

// ServicedText returns the selection of the element with the keyboard
// focus: of a text input, or of a text input client, which they may
// replace, of an element's TextServices, or of selectable text.
func (t textServices) ServicedText() (string, bool) {
	e := t.e
	x := e.ext[e.focused]
	if e.focused == 0 || x == nil {
		if sc := e.scopeOfText(e.focused); sc != nil {
			return sc.selected(), false
		}
		return "", false
	}
	switch w := x.widget.(type) {
	case *textEdit:
		if w.password {
			return "", false
		}
		return w.selected(), !w.readOnly && e.n(e.focused).flags&flagDisabled == 0
	case *clientEditor:
		if c := w.client(); c != nil {
			text, _ := c.TextForRange(c.Selection().Range)
			return text, true
		}
	}
	if x.serviced != nil {
		return x.serviced(), false
	}
	if sc := e.scopeOfText(e.focused); sc != nil {
		return sc.selected(), false
	}
	if sc := x.selecting(); sc != nil {
		return sc.selected(), false
	}
	if tn, ok := x.widget.(*textNode); ok {
		return tn.selected(), false
	}
	return "", false
}

// ReplaceServicedText puts what a service gave in place of the selection
// of the text input or the text input client with the keyboard focus, as
// if typed.
func (t textServices) ReplaceServicedText(text string) {
	e := t.e
	x := e.ext[e.focused]
	if e.focused == 0 || x == nil {
		return
	}
	switch w := x.widget.(type) {
	case *textEdit:
		if !w.readOnly && e.n(e.focused).flags&flagDisabled == 0 {
			e.handle(func() { w.insert(text, false, 0, 0) })
		}
	case *clientEditor:
		if c := w.client(); c != nil {
			e.handle(func() {
				r := c.Selection().Range
				c.ReplaceText(&r, text)
			})
		}
	}
	e.wake()
}

// textMenu reports whether the context menu of id is one of text, which
// the system adds its items of text to: its services and Writing Tools.
func (e *engine) textMenu(id nodeID) bool {
	x := e.ext[id]
	if x == nil {
		return false
	}
	switch w := x.widget.(type) {
	case *textEdit, *clientEditor, textClient:
		return true
	case *textNode:
		if w.selectable {
			return true
		}
	}
	return x.serviced != nil || x.selecting() != nil
}

// selected returns the text the selection holds: its texts' parts joined
// by newlines.
func (sc *selScope) selected() string {
	var out strings.Builder
	for i, p := range sc.parts() {
		if i > 0 {
			out.WriteByte('\n')
		}
		if e := sc.e; e.inline != nil && e.n(p.Element.id).first != 0 {
			// The elements in its lines, as their text.
			out.WriteString(e.inline.plain(p.Element.id, p.Start, p.End))
			continue
		}
		out.WriteString(string([]rune(p.Text)[p.Start:p.End]))
	}
	return out.String()
}

// MenuOfText reports whether the context menu shown is one of text, to
// which the system adds its items for text: macOS's services and Writing
// Tools.
func (t *Tester) MenuOfText() bool { return t.h.menu != nil && t.h.menu.Text }

// ServicedText returns the text the system's services of text get, as
// macOS's Services and Writing Tools: the selection of the element with
// the keyboard focus, or of selectable text; and whether they may replace
// it.
func (t *Tester) ServicedText() (string, bool) { return textServices{t.e}.ServicedText() }

// ReplaceServicedText puts text in place of what ServicedText returns, as
// a service that changes text does.
func (t *Tester) ReplaceServicedText(text string) {
	textServices{t.e}.ReplaceServicedText(text)
	t.Frame()
}
