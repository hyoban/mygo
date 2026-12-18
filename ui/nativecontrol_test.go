package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// fakeViews is a surface showing views of the system's, as AppKit would.
type fakeViews struct {
	controls []*fakeControl
	lists    []*fakeList
	placed   []platform.NativeViewPlacement
}

func (s *fakeViews) PlaceNativeViews(views []platform.NativeViewPlacement) {
	s.placed = append(s.placed[:0], views...)
}

func (s *fakeViews) NewControl(kind platform.ControlKind, h platform.ControlHandler) platform.Control {
	c := &fakeControl{kind: kind, h: h, enabled: true, selected: -1}
	s.controls = append(s.controls, c)
	return c
}

func (s *fakeViews) NewSourceList(h platform.SourceListHandler) platform.SourceList {
	l := &fakeList{h: h, open: map[uint64]bool{}, kids: map[uint64][]uint64{}, rows: map[uint64]platform.SourceListItem{}}
	s.lists = append(s.lists, l)
	return l
}

type fakeSystemView struct{ focus, closed bool }

func (v *fakeSystemView) Focus()            { v.focus = true }
func (v *fakeSystemView) TabInto(back bool) { v.focus = true }
func (v *fakeSystemView) HasFocus() bool    { return v.focus }
func (v *fakeSystemView) Blur()             { v.focus = false }
func (v *fakeSystemView) Close()            { v.closed = true }

type fakeControl struct {
	fakeSystemView
	kind                            platform.ControlKind
	h                               platform.ControlHandler
	title, text, placeholder, label string
	checked, enabled                bool
	items                           []string
	selected                        int
}

func (c *fakeControl) SetCheckbox(title string, checked bool) { c.title, c.checked = title, checked }
func (c *fakeControl) SetItems(items []string, selected int) {
	c.items, c.selected = slices.Clone(items), selected
}
func (c *fakeControl) SetText(text, placeholder string) { c.text, c.placeholder = text, placeholder }
func (c *fakeControl) SetEnabled(enabled bool)          { c.enabled = enabled }
func (c *fakeControl) SetLabel(label string)            { c.label = label }
func (c *fakeControl) Checked() bool                    { return c.checked }
func (c *fakeControl) Selected() int                    { return c.selected }
func (c *fakeControl) Text() string                     { return c.text }
func (c *fakeControl) FittingSize() (float64, float64)  { return 80, 22 }

// nativeTester tests view in a window showing the system's controls.
func nativeTester(view func()) (*Tester, *fakeViews) {
	s := &fakeViews{}
	tt := newTesterWith(func(h *testHost) { h.plat.views = s }, view, 400, 300)
	tt.Frame()
	return tt, s
}

func TestNativeCheckboxAndPopUp(t *testing.T) {
	sync, plan, show, disabled := NewSignal(false), NewSignal("Pro"), NewSignal(true), NewSignal(false)
	var syncChanged, planChanged int
	tt, s := nativeTester(func() {
		Column().Children(func() {
			Show(show, func() {
				NativeCheckbox(sync, "Sync").Disabled(disabled).OnChange(func() { syncChanged++ })
			})
			NativePopUpButton(plan, []string{"Free", "Pro", "Team"}).OnChange(func() { planChanged++ })
		})
	})
	if len(s.controls) != 2 || len(s.placed) != 2 {
		t.Fatalf("%d controls, %d placed, not 2", len(s.controls), len(s.placed))
	}
	box, pop := s.controls[0], s.controls[1]
	if box.title != "Sync" || box.checked || !box.enabled {
		t.Errorf("check box %+v", box)
	}
	if !slices.Equal(pop.items, []string{"Free", "Pro", "Team"}) || pop.selected != 1 {
		t.Errorf("pop-up button shows %q, %d chosen", pop.items, pop.selected)
	}
	if f := s.placed[0].Frame; f.W != 80 || f.H != 22 {
		t.Errorf("the check box shows at %v, not its own size", f)
	}

	box.checked = true
	box.h.Changed()
	tt.Frame()
	if !sync.Peek() || syncChanged != 1 {
		t.Errorf("clicking the check box: sync %v, OnChange ran %v times", sync.Peek(), syncChanged)
	}
	pop.selected = 2
	pop.h.Changed()
	tt.Frame()
	if plan.Peek() != "Team" || planChanged != 1 {
		t.Errorf("choosing Team: plan %q, OnChange ran %v times", plan.Peek(), planChanged)
	}
	plan.Set("Free")
	tt.Frame()
	if pop.selected != 0 || planChanged != 1 {
		t.Errorf("the app chose Free: the button shows %d, OnChange ran %v times", pop.selected, planChanged)
	}
	disabled.Set(true)
	tt.Frame()
	if box.enabled {
		t.Error("a disabled check box stays enabled")
	}
	show.Set(false)
	tt.Frame()
	if !box.closed || len(s.placed) != 1 {
		t.Error("the check box stays once its element goes")
	}
}

func TestNativeSearchField(t *testing.T) {
	query := NewSignal("")
	var keys []Key
	var f *NativeFieldElement
	tt, s := nativeTester(func() {
		Column().Children(func() {
			f = NativeSearchField(query).Placeholder("Filter").Label("Filter Files").OnFieldKey(func(k Key) bool {
				keys = append(keys, k)
				return k == KeyDown
			})
			Button("After")
		})
	})
	c := s.controls[0]
	if c.placeholder != "Filter" || c.label != "Filter Files" {
		t.Errorf("search field %+v", c)
	}
	c.text = "main"
	c.h.Changed()
	tt.Frame()
	if query.Peek() != "main" || c.placeholder != "Filter" {
		t.Errorf("typing: query %q, placeholder %q", query.Peek(), c.placeholder)
	}
	if !c.h.Key(platform.KeyDown) || c.h.Key(platform.KeyUp) || !slices.Equal(keys, []Key{KeyDown, KeyUp}) {
		t.Errorf("the keys passed on reach OnFieldKey as %v", keys)
	}
	f.Focus()
	tt.Frame()
	if !c.focus {
		t.Error("Focus doesn't give the field the keyboard")
	}
	c.h.TabOut(false)
	tt.Frame()
	if !tt.Focused("After") || c.focus {
		t.Error("Tab out of the field doesn't move on to the next element")
	}
}

// fakeList is an outline view: its rows follow the items open.
type fakeList struct {
	fakeSystemView
	h        platform.SourceListHandler
	open     map[uint64]bool
	kids     map[uint64][]uint64
	rows     map[uint64]platform.SourceListItem
	selected uint64
	scrolled uint64
	style    platform.SourceListStyle
	reloads  int
	expands  int
}

func (l *fakeList) children(id uint64) []uint64 {
	k, ok := l.kids[id]
	if !ok {
		k = l.h.Children(id)
		l.kids[id] = k
	}
	return k
}

func (l *fakeList) Visible() []uint64 {
	var out []uint64
	var walk func(id uint64)
	walk = func(id uint64) {
		for _, k := range l.children(id) {
			out = append(out, k)
			if l.open[k] {
				walk(k)
			}
		}
	}
	walk(0)
	return out
}

// titles shows the rows, asking for those it has not.
func (l *fakeList) titles() []string {
	var out []string
	for _, id := range l.Visible() {
		r, ok := l.rows[id]
		if !ok {
			r = l.h.Item(id)
			l.rows[id] = r
		}
		out = append(out, r.Title)
	}
	return out
}

func (l *fakeList) Reload(id uint64) {
	l.reloads++
	if id == 0 {
		clear(l.kids)
		clear(l.rows)
		return
	}
	delete(l.kids, id)
	delete(l.rows, id)
}
func (l *fakeList) Expand(id uint64, open, _ bool) {
	l.open[id] = open
	l.expands++
}
func (l *fakeList) Expanded(id uint64) bool { return l.open[id] }
func (l *fakeList) Update(f func())         { f() }
func (l *fakeList) Refresh(ids []uint64, rows []platform.SourceListItem) {
	for i, id := range ids {
		l.rows[id] = rows[i]
	}
}
func (l *fakeList) Forget(ids []uint64) {
	for _, id := range ids {
		delete(l.rows, id)
	}
}
func (l *fakeList) Select(id uint64)                        { l.selected = id }
func (l *fakeList) ScrollTo(id uint64)                      { l.scrolled = id }
func (l *fakeList) SetStyle(style platform.SourceListStyle) { l.style = style }

// id returns the item of the row showing title.
func (l *fakeList) id(title string) uint64 {
	l.titles()
	for id, r := range l.rows {
		if r.Title == title {
			return id
		}
	}
	return 0
}

func TestSourceList(t *testing.T) {
	dirs := NewSignalFunc(map[string][]string{"": {"a", "z"}, "a": {"a/b", "a/c"}}, func(a, b map[string][]string) bool { return false })
	badge := NewSignal("M")
	sel, open := NewSignal(""), NewSet[string]()
	copied := ""
	var list *SourceListElement[string, string]
	view := func() {
		list = SourceList(func() []string { return dirs.Get()[""] }, func(p string) string { return p },
			func(p string) []string { return dirs.Get()[p] },
			func(p string) SourceListItem {
				it := SourceListItem{Title: p, Menu: func(m *Menu) { m.Item("Copy").OnClick(func() { copied = p }) }}
				if p == "a/b" {
					it.Badges = []SourceListBadge{{Text: badge.Get()}}
				}
				return it
			}).Select(sel).Expanded(open).Style(style.Grow(1))
	}
	tt, s := nativeTester(view)
	l := s.lists[0]
	if got := l.titles(); !slices.Equal(got, []string{"a", "z"}) {
		t.Fatalf("the list shows %q", got)
	}
	open.Add("a")
	sel.Set("a/c")
	list.ScrollToKey("a/c")
	tt.Frame()
	if got := l.titles(); !slices.Equal(got, []string{"a", "a/b", "a/c", "z"}) {
		t.Fatalf("a open, the list shows %q", got)
	}
	if l.selected != l.id("a/c") || l.scrolled != l.id("a/c") {
		t.Errorf("chose and scrolled to %d and %d, not %d", l.selected, l.scrolled, l.id("a/c"))
	}
	badge.Set("A")
	tt.Frame()
	if b := l.rows[l.id("a/b")].Badges; len(b) != 1 || b[0].Text != "A" {
		t.Errorf("the badge changed, the row shows %v", b)
	}
	// The user's doing.
	l.h.Selected(l.id("z"))
	l.h.Expanded(l.id("a"), false)
	l.open[l.id("a")] = false
	tt.Frame()
	if sel.Peek() != "z" || open.PeekHas("a") {
		t.Errorf("the user chose z and closed a: %q chosen, a open %v", sel.Peek(), open.PeekHas("a"))
	}
	if m := l.h.Menu(l.id("z")); m == nil || len(m.Items) != 1 {
		t.Errorf("z's menu is %v", m)
	} else if l.h.MenuChosen(l.id("z"), m.Items[0].ID); copied != "z" {
		t.Errorf("chose Copy, copied %q", copied)
	}
	// Children changing inside a closed item show as it opens.
	dirs.Set(map[string][]string{"": {"a", "z"}, "a": {"a/b"}})
	tt.Frame()
	open.Add("a")
	tt.Frame()
	if got := l.titles(); !slices.Equal(got, []string{"a", "a/b", "z"}) {
		t.Errorf("a lost a child, the list shows %q", got)
	}
	list.Focus()
	tt.Frame()
	if !l.focus {
		t.Error("Focus doesn't give the list the keyboard")
	}

	// Drawn, where the system has none.
	open.Clear()
	dt := NewTester(view, 300, 300)
	if err := dt.Click("z"); err != nil || sel.Peek() != "z" {
		t.Fatalf("clicked z, %q chosen: %v", sel.Peek(), err)
	}
	open.Add("a")
	sel.Set("a/b")
	list.ScrollToKey("a/b")
	dt.Frame()
	if !dt.HasText("a/b") || !dt.HasText("A") {
		t.Errorf("a open, the drawn list shows %q", dt.Texts())
	}
	if u := dt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestSourceListCollapseWithExpandedChild(t *testing.T) {
	dirs := map[string][]string{"": {"a"}, "a": {"a/b"}, "a/b": {"a/b/c"}}
	open := NewSet("a", "a/b")
	tt, s := nativeTester(func() {
		SourceList(dirs[""], func(p string) string { return p },
			func(p string) []string { return dirs[p] },
			func(p string) SourceListItem { return SourceListItem{Title: p} }).Expanded(open)
	})
	l := s.lists[0]
	if got := l.titles(); !slices.Equal(got, []string{"a", "a/b", "a/b/c"}) {
		t.Fatalf("expanded list shows %q", got)
	}

	// AppKit collapses parent and child before notifying child then parent.
	a, b := l.id("a"), l.id("a/b")
	l.expands = 0
	l.open[a], l.open[b] = false, false
	l.h.Expanded(b, false)
	if l.open[a] {
		t.Fatal("reopened the parent during its child's collapse notification")
	}
	l.h.Expanded(a, false)
	tt.Frame()
	if l.expands != 0 {
		t.Errorf("called Expand %d times for a native collapse", l.expands)
	}
	if open.PeekLen() != 0 || l.open[a] || l.open[b] {
		t.Fatalf("after collapse, open keys %q, native state %v", open.PeekKeys(), l.open)
	}
	open.Add("a")
	tt.Frame()
	if got := l.titles(); !slices.Equal(got, []string{"a", "a/b"}) {
		t.Errorf("reopened parent shows %q", got)
	}
}
