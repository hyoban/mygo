package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestTextServicesOfInput(t *testing.T) {
	text := NewSignal("hello world")
	tt := NewTester(func() {
		TextInput(text).Label("name").AutoFocus()
	}, 300, 100)
	tt.Frame()
	if got, editable := tt.ServicedText(); got != "" || !editable {
		t.Errorf("nothing selected, the services get %q, editable %v", got, editable)
	}
	tt.Command("selectAll")
	if got, editable := tt.ServicedText(); got != "hello world" || !editable {
		t.Errorf("all selected, the services get %q, editable %v", got, editable)
	}
	// What a service gives back takes the selection's place, as typed.
	tt.ReplaceServicedText("Hello, World!")
	if got := text.Peek(); got != "Hello, World!" {
		t.Errorf("the service's text left %q", got)
	}
}

func TestTextServicesOfPassword(t *testing.T) {
	text := NewSignal("secret")
	tt := NewTester(func() {
		TextInput(text).Password(true).Label("password").AutoFocus()
	}, 300, 100)
	tt.Frame()
	tt.Command("selectAll")
	if got, _ := tt.ServicedText(); got != "" {
		t.Errorf("a password gives the services %q", got)
	}
}

func TestTextServicesOfSelectableText(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Label("notes").Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text("Alpha beta")
			Text("Gamma delta")
		})
	}, 300, 150)
	r, _ := tt.Find("Alpha beta")
	tt.ClickAt(r.Center())
	tt.Command("selectAll")
	const all = "Alpha beta\nGamma delta"
	if got, editable := tt.ServicedText(); got != all || editable {
		t.Errorf("the services get %q, editable %v, of the selection", got, editable)
	}
	// Nothing takes the place of text that cannot be edited.
	tt.ReplaceServicedText("x")
	if got, _ := tt.ServicedText(); got != all {
		t.Errorf("replacing selectable text left %q selected", got)
	}
}

func TestTextServicesOfElement(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Size(50)).Label("drawn").Focusable().AutoFocus().TextServices(func() string { return "chosen" })
	}, 300, 100)
	tt.Frame()
	if got, editable := tt.ServicedText(); got != "chosen" || editable {
		t.Errorf("the services get %q, editable %v", got, editable)
	}
}

func TestTextMenusAreMarked(t *testing.T) {
	text := NewSignal("hello")
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			TextInput(text).Label("name")
			Button("Sort").Menu(func(m *Menu) { m.Item("Name") })
			Button("Row").ContextMenu(func(m *Menu) { m.Item("Rename") })
			Text("Selectable").Selectable()
		})
	}, 300, 200)
	for _, c := range []struct {
		name string
		open func() error
		text bool
	}{
		{"a text input's", func() error { return tt.RightClick("name") }, true},
		{"a selectable text's", func() error { return tt.RightClick("Selectable") }, true},
		{"a menu button's", func() error { return tt.Click("Sort") }, false},
		{"another element's", func() error { return tt.RightClick("Row") }, false},
	} {
		tt.h.menu = nil
		if err := c.open(); err != nil {
			t.Fatal(err)
		}
		if tt.h.menu == nil {
			t.Fatalf("%s menu did not open", c.name)
		}
		if tt.MenuOfText() != c.text {
			t.Errorf("%s menu is marked of text %v, want %v", c.name, tt.MenuOfText(), c.text)
		}
	}
}
