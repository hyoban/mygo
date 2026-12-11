package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// systemTips tests view in a window whose system shows tooltips, and
// tells the one it shows.
func systemTips(view func()) (tt *Tester, tip func() (string, Rect)) {
	var text string
	var at Rect
	tt = newTesterWith(func(h *testHost) {
		h.plat.tips = func(s string, r Rect) { text, at = s, r }
	}, view, 400, 300)
	tt.Frame()
	return tt, func() (string, Rect) { return text, at }
}

// Where the system shows tips, Tooltip draws none: it gives the host the
// tip of the element under the pointer, a disabled one's too, and where
// the element shows, and none over no tip or while a button is down.
func TestTooltipSystem(t *testing.T) {
	text := NewSignal("Saves the file")
	tt, tip := systemTips(func() {
		Column().Style(style.Padding(40), style.Gap(20)).Children(func() {
			Button("Save").Label("save").Tooltip(text)
			Button("Open").Label("open").Tooltip("Opens a file").Disabled(true)
		})
	})
	s, _ := tt.Find("save")
	tt.MoveTo(s.Center())
	if got, at := tip(); got != "Saves the file" || at != s {
		t.Errorf("tip %q at %v, want over %v", got, at, s)
	}
	text.Set("Saves it")
	tt.Advance(time.Second)
	if got, _ := tip(); got != "Saves it" {
		t.Errorf("the tip changed, the system shows %q", got)
	}
	if tt.HasText("Saves it") {
		t.Error("a tip is drawn where the system shows them")
	}
	o, _ := tt.Find("open")
	tt.MoveTo(o.Center())
	if got, at := tip(); got != "Opens a file" || at != o {
		t.Errorf("over the disabled button: tip %q at %v", got, at)
	}
	tt.MoveTo(s.Center())
	tt.PressButton(s.Center(), 0, 1)
	if got, _ := tip(); got != "" {
		t.Errorf("tip %q while the button is down", got)
	}
	tt.ReleaseButton(s.Center(), 0)
	tt.MoveTo(Point{390, 290})
	if got, _ := tip(); got != "" {
		t.Errorf("tip %q over no element with one", got)
	}
}

// Where the system shows the pointer's tips, the keyboard focus's tip is
// drawn still, and none goes to the system while it shows.
func TestTooltipSystemFocus(t *testing.T) {
	tt, tip := systemTips(func() {
		Column().Style(style.Padding(40), style.Gap(20)).Children(func() {
			Button("Save").Label("save").Tooltip("Saves the file")
			Button("Open").Label("open").Tooltip("Opens a file")
		})
	})
	tt.Key(0, KeyTab)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip for the focus; texts %q", tt.Texts())
	}
	o, _ := tt.Find("open")
	tt.MoveTo(o.Center())
	tt.Advance(time.Second)
	if got, _ := tip(); !tt.HasText("Saves the file") || got != "" {
		t.Errorf("with the focus's tip drawn: texts %q, system's tip %q", tt.Texts(), got)
	}
	// Escape hides the focus's tip; the pointer's goes to the system then.
	tt.Key(0, KeyEscape)
	tt.Frame()
	if got, _ := tip(); tt.HasText("Saves the file") || tt.HasText("Opens a file") || got != "Opens a file" {
		t.Errorf("after Escape: texts %q, system's tip %q", tt.Texts(), got)
	}
}

// A tip with a look of the app's is drawn, not the system's.
func TestTooltipSystemLook(t *testing.T) {
	tt, tip := systemTips(func() {
		Column().Style(style.Padding(40)).Tooltip("Outer").Children(func() {
			TooltipBase(Button("Rich").Label("rich"), "Rich", func(Element) { Text("Rich tip") })
		})
	})
	r, _ := tt.Find("rich")
	tt.MoveTo(r.Center())
	tt.Advance(time.Second)
	if got, _ := tip(); got != "" || !tt.HasText("Rich tip") {
		t.Errorf("the system shows %q, the window %q", got, tt.Texts())
	}
}
