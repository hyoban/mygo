package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// NativeCheckbox returns a check box toggling checked, with its title, as
// the system draws one: AppKit's NSButton on macOS, at its own size.
// Elsewhere, and without a window, it is a Checkbox. OnChange runs as the
// user clicks it.
//
//	ui.NativeCheckbox(app.sync, "Sync across devices")
func NativeCheckbox(checked *Signal[bool], title string) Element {
	c := here()
	b := newNativeControl(c, platform.ControlCheckbox)
	if b == nil {
		return Checkbox(checked, title)
	}
	b.el.Label(title)
	b.changed = func() { setByUser(b.e, b.el.id, checked, b.n.Checked()) }
	follow(func() {
		b.n.SetCheckbox(title, checked.Get())
		b.fit()
	})
	return b.el
}

// NativePopUpButton returns a pop-up button choosing one of options into
// selected, as the system draws one: AppKit's NSPopUpButton on macOS, at
// its own size unless given a width. Elsewhere, and without a window, it
// is a Select. OnChange runs as the user chooses. Name it with Label.
//
//	ui.NativePopUpButton(app.plan, []string{"Free", "Pro", "Team"}).Label("Plan")
func NativePopUpButton[V ListValue[string]](selected *Signal[string], options V) Element {
	c := here()
	b := newNativeControl(c, platform.ControlPopUp)
	if b == nil {
		return Select(selected, options)
	}
	read := listReader[string](options)
	var items []string
	b.changed = func() {
		if i := b.n.Selected(); i >= 0 && i < len(items) {
			setByUser(b.e, b.el.id, selected, items[i])
		}
	}
	follow(func() {
		items = read()
		b.n.SetItems(items, slices.Index(items, selected.Get()))
		b.fit()
	})
	return b.el
}

// NativeFieldElement is a NativeTextField or a NativeSearchField.
type NativeFieldElement struct {
	Element
	b *nativeControl
	// drawn is the field of MyGo's own where the system has none.
	drawn *TextInputElement
}

// Placeholder shows v while the field is empty.
func (f *NativeFieldElement) Placeholder[V StringValue](v V) *NativeFieldElement {
	if f.drawn != nil {
		f.drawn.Placeholder(v)
		return f
	}
	bindString(v, func(s string) {
		f.b.placeholder = s
		f.b.n.SetText(f.b.text(), s)
	})
	return f
}

// Label names the field for assistive technology.
func (f *NativeFieldElement) Label[V StringValue](v V) *NativeFieldElement {
	f.Element.Label(v)
	if f.b != nil {
		bindString(v, f.b.n.SetLabel)
	}
	return f
}

// OnChange runs fn after the user edits the text.
func (f *NativeFieldElement) OnChange(fn func()) *NativeFieldElement {
	f.Element.OnChange(fn)
	return f
}

// Style styles the field, as Element.Style.
func (f *NativeFieldElement) Style(attrs ...style.Attr) *NativeFieldElement {
	f.Element.Style(attrs...)
	return f
}

// OnFieldKey hears the keys the field has no use for, as the list it
// filters takes them: KeyDown, KeyUp, KeyEnter, and KeyEscape while a
// search field is empty (with text, Escape clears it). fn reports whether
// it took the key.
func (f *NativeFieldElement) OnFieldKey(fn func(key Key) bool) *NativeFieldElement {
	if f.drawn != nil {
		f.drawn.OnTextKey(func(k TextKey) bool {
			switch {
			case k.Mods != 0:
			case k.Key == KeyDown, k.Key == KeyUp, k.Key == KeyEnter, k.Key == KeyEscape && f.drawn.ed.text == "":
				return fn(k.Key)
			}
			return false
		})
		return f
	}
	f.b.onKey = fn
	return f
}

// NativeTextField returns a field of text editing text, as the system
// draws one: AppKit's NSTextField on macOS, at its own height and 160 DIPs
// wide unless given a width. Elsewhere, and without a window, it is a
// TextInput.
//
//	ui.NativeTextField(app.name).Placeholder("Name").Style(s.Width(220))
func NativeTextField(text *Signal[string]) *NativeFieldElement {
	c := here()
	b := newNativeControl(c, platform.ControlTextField)
	if b == nil {
		in := TextInput(text)
		return &NativeFieldElement{Element: in.Element, drawn: in}
	}
	_, h := b.n.FittingSize()
	b.el.baseStyle(style.AlignSelf(style.Start), style.NoShrink(true), style.Width(160), style.Height(float32(h)))
	return nativeField(b, text)
}

// NativeSearchField returns a field for searching, editing query, as the
// system draws one: AppKit's NSSearchField on macOS, with its magnifying
// glass and button clearing it, which handles the keyboard while it has
// it, as a web view's page does (see WebView). It shows at its own height
// in the middle of the element, which takes that height unless given one.
// Elsewhere, and without a window, it is a SearchField.
//
//	ui.NativeSearchField(app.query).Placeholder("Filter").OnFieldKey(func(k ui.Key) bool {
//		if k == ui.KeyDown {
//			files.Focus()
//		}
//		return k == ui.KeyDown
//	})
func NativeSearchField(query *Signal[string]) *NativeFieldElement {
	c := here()
	b := newNativeControl(c, platform.ControlSearchField)
	if b == nil {
		in := SearchField(query)
		return &NativeFieldElement{Element: in.Element, drawn: in}
	}
	_, h := b.n.FittingSize()
	b.el.baseStyle(style.AlignSelf(style.Stretch), style.NoShrink(true), style.Height(float32(h)))
	f := nativeField(b, query)
	return f.Placeholder(l10n.Search)
}

// nativeField has b edit text.
func nativeField(b *nativeControl, text *Signal[string]) *NativeFieldElement {
	b.text = text.Peek
	b.changed = func() { setByUser(b.e, b.el.id, text, b.n.Text()) }
	follow(func() { b.n.SetText(text.Get(), b.placeholder) })
	return &NativeFieldElement{Element: b.el, b: b}
}

// nativeControl is the system's control of a NativeCheckbox,
// NativePopUpButton, NativeTextField or NativeSearchField, and its
// handler.
type nativeControl struct {
	e  *engine
	el Element
	n  platform.Control
	// changed takes the value the user left the control with.
	changed func()
	// onKey hears the keys a field passes on, nil for none; text is the
	// field's text, and placeholder what it shows while empty.
	onKey       func(Key) bool
	text        func() string
	placeholder string
	enabled     bool
}

// newNativeControl makes an element showing a control of the kind: nil,
// making none, where the window has none.
func newNativeControl(c *Context, kind platform.ControlKind) *nativeControl {
	if c.e == nil {
		return nil // outside a view, which the drawn control tells
	}
	surface, ok := c.e.systemSurface().(platform.ControlSurface)
	if !ok {
		return nil
	}
	b := &nativeControl{e: c.e, enabled: true}
	b.el = c.add(kindBox)
	b.n = surface.NewControl(kind, b)
	c.e.showSystem(b.el.id, b.n).painted = func(p *Painter) {
		if on := !p.Disabled(); on != b.enabled {
			b.enabled = on
			b.n.SetEnabled(on)
		}
	}
	return b
}

// fit gives the element the control's own size.
func (b *nativeControl) fit() {
	if b.e.n(b.el.id).flags&flagRemoved != 0 {
		return
	}
	w, h := b.n.FittingSize()
	b.el.baseStyle(style.AlignSelf(style.Start), style.NoShrink(true), style.Width(float32(w)), style.Height(float32(h)))
}

// Changed, Key and TabOut hear the control (platform.ControlHandler).
func (b *nativeControl) Changed() {
	if b.el.node() != 0 {
		b.e.handle(b.changed)
	}
}

func (b *nativeControl) Key(key platform.Key) (took bool) {
	if b.onKey == nil || b.el.node() == 0 {
		return false
	}
	switch key {
	case platform.KeyDown, platform.KeyUp, platform.KeyEnter, platform.KeyEscape:
		b.e.handle(func() { took = b.onKey(Key(key)) })
	}
	return took
}

func (b *nativeControl) TabOut(back bool) { b.e.tabFrom(b.el.id, b.el.gen, back) }
