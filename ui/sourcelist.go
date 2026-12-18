package ui

import (
	"bytes"
	"image"
	"image/png"
	"maps"
	"slices"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// SourceListItem is the row of an item of a SourceList: an icon, a title,
// and badges at its end.
type SourceListItem struct {
	Title string
	// TitlePrefix shows before the title, muted, as a commit's scope
	// before its summary.
	TitlePrefix string
	// Bold shows the title bold, as a message list's subjects.
	Bold bool
	// Subtitle is a second line under the title, muted: give the rows
	// room for it with RowHeight.
	Subtitle string
	// Symbol is the name of an SF Symbol shown before the title, in Tint,
	// or the accent color without one, as Finder's sidebar shows its
	// folders. Only macOS has them.
	Symbol string
	// Image is shown before the title in place of a symbol, as big as the
	// row's icons: draw it at twice their size, 32 pixels square for a row
	// of 16 points. With Template, it is a mask colored as Tint, or as
	// muted text without one, and as the text of a row chosen; otherwise
	// it keeps its colors. The list converts each image once: give the
	// same image, a pointer such as an *image.RGBA, for the rows showing
	// it.
	Image    image.Image
	Template bool
	Tint     style.Color
	// ImageSize is the side of the icon in DIPs, 0 for the row's own.
	ImageSize float32
	// SubtitleImage is shown before the subtitle in its own colors, as a
	// message list shows its senders' pictures: as tall as the row's
	// icons and as wide as its proportions make it, so draw it at twice
	// that height. The list converts it once, as Image.
	SubtitleImage image.Image
	// Dimmed shows the title muted.
	Dimmed bool
	// Badges show at the end of the row: counts, a status.
	Badges []SourceListBadge
	// Busy shows a spinner at the end of the row, as of work under way.
	Busy    bool
	Tooltip string
	// Group makes the row the heading of a section, its items its
	// children, as the sidebars of Finder and Mail head theirs.
	Group bool
	// Menu builds the row's context menu, as Element.ContextMenu's build.
	Menu func(m *Menu)
	// OnClick runs when the row is clicked, after it is chosen.
	OnClick func()
}

// SourceListBadge is a short text at the end of a SourceList's row.
type SourceListBadge struct {
	Text string
	// Color is the text's, muted without one.
	Color style.Color
	Bold  bool
	// Digits shows digits of equal widths, as counts line up.
	Digits bool
}

// SourceListElement is a SourceList.
type SourceListElement[T any, K comparable] struct {
	Element
	// n is the system's list, and tree the list drawn where it has none.
	n    *sourceList[T, K]
	tree *TreeElement[T, K]
	look platform.SourceListStyle
}

// SourceList returns a list of items in a tree as a sidebar shows them:
// the system's own where it has one, AppKit's outline view in the source
// list style on macOS, and a Tree of the rows elsewhere, and without a
// window. roots are the items at the top, keyed by key, children an
// item's children, nil for an item without any, and item describes an
// item's row. What children and item read, as signals, the list follows:
// the rows that changed show anew. They answer the list as it shows the
// items, also between frames: they must change nothing.
//
// The system's list draws its rows, and handles the pointer and the
// keyboard while it has it, as a web view's page does (see WebView): it
// shows in the element's content box, under what paints after it, and Tab
// leaves it for the next element.
//
//	ui.SourceList(app.roots, func(p string) string { return p }, app.entries, func(p string) ui.SourceListItem {
//		return ui.SourceListItem{Title: path.Base(p), Symbol: "folder"}
//	}).Select(app.file).Expanded(app.open).Style(s.Grow(1))
func SourceList[T any, K comparable, V ListValue[T]](roots V, key func(T) K, children func(T) []T, item func(T) SourceListItem) *SourceListElement[T, K] {
	c := here()
	if c.e != nil {
		if surface, ok := c.e.systemSurface().(platform.SourceListSurface); ok {
			return newSourceList(c, surface, listReader[T](roots), key, children, item)
		}
	}
	l := &SourceListElement[T, K]{}
	bitmaps := map[image.Image]*Bitmap{}
	l.tree = Tree(roots, key, children, func(it T, r TreeRow) { drawSourceRow(r, bitmaps, func() SourceListItem { return item(it) }) })
	l.tree.RowLabel(func(it T) string { return item(it).Title })
	l.Element = l.tree.Element
	return l
}

// Select has the user choose an item, whose key sel holds, which the app
// may set too: a key no item has, as the zero one of no choice, chooses
// none.
func (l *SourceListElement[T, K]) Select(sel *Signal[K]) *SourceListElement[T, K] {
	if l.tree != nil {
		l.tree.Select(sel)
		return l
	}
	l.n.sel.Set(sel)
	return l
}

// Expanded makes set the keys of the items showing their children, which
// the user changes and the app may too.
func (l *SourceListElement[T, K]) Expanded(set *Set[K]) *SourceListElement[T, K] {
	if l.tree != nil {
		l.tree.Expanded(set)
		return l
	}
	l.n.open.Set(set)
	return l
}

// Inset shows the rows as an inset list's, as an inspector's or a
// window's own list, rather than a sidebar's.
func (l *SourceListElement[T, K]) Inset() *SourceListElement[T, K] {
	l.look.Inset = true
	return l.restyle()
}

// RowHeight is the height of all rows, rather than that of a sidebar's
// rows in the system's settings.
func (l *SourceListElement[T, K]) RowHeight(h float32) *SourceListElement[T, K] {
	if l.tree != nil {
		l.tree.RowHeight(h)
	}
	l.look.RowHeight = float64(h)
	return l.restyle()
}

// Flat leaves the rows no room for arrows, as a list of items without
// children, as Mail's list of messages.
func (l *SourceListElement[T, K]) Flat() *SourceListElement[T, K] {
	if l.tree != nil {
		l.tree.tree.prefix = func(TreeRow) {}
	}
	l.look.Flat = true
	return l.restyle()
}

func (l *SourceListElement[T, K]) restyle() *SourceListElement[T, K] {
	if l.n != nil {
		l.n.n.SetStyle(l.look)
	}
	return l
}

// Label names the list for assistive technology.
func (l *SourceListElement[T, K]) Label[V StringValue](v V) *SourceListElement[T, K] {
	l.Element.Label(v)
	return l
}

// Style styles the element, as Element.Style.
func (l *SourceListElement[T, K]) Style(attrs ...style.Attr) *SourceListElement[T, K] {
	l.Element.Style(attrs...)
	return l
}

// ScrollToKey scrolls as little as shows the row of the item of key k,
// once the next frame lists it: an item the app just opened its way to.
func (l *SourceListElement[T, K]) ScrollToKey(k K) {
	if !l.Valid() {
		return
	}
	e := l.c.e
	e.beforeLayout = append(e.beforeLayout, func() {
		switch {
		case !l.Valid():
		case l.n != nil:
			if id, ok := l.n.ids[k]; ok && slices.Contains(l.n.last, id) {
				l.n.n.ScrollTo(id)
			}
		default:
			for i, en := range l.tree.items {
				if l.tree.tree.key(en.item) == k {
					l.tree.ScrollTo(i, 0)
					return
				}
			}
		}
	})
	e.wake()
}

// sourceList is the system's list of a SourceList, and its handler: its
// items are numbered from 1.
type sourceList[T any, K comparable] struct {
	e        *engine
	el       Element
	n        platform.SourceList
	key      func(T) K
	roots    []T
	children func(T) []T
	item     func(T) SourceListItem
	sel      *Signal[*Signal[K]]
	open     *Signal[*Set[K]]
	ids      map[K]uint64
	items    []T
	// told are the children the list was given of each item asked, and
	// rows follow the rows it shows.
	told map[uint64][]uint64
	rows map[uint64]*sourceRow
	pngs map[image.Image][]byte
	// last are the items of the rows the list shows, opened those of them
	// showing their children, and selected the one it shows chosen.
	last     []uint64
	opened   []sourceBranch
	selected uint64
	// pending holds the outline's notifications until the next turn.
	pending []sourceBranch
	// menu are the items of the row's menu showing.
	menu []*MenuItem
}

// sourceBranch is an item with children, open or not.
type sourceBranch struct {
	id   uint64
	open bool
}

// sourceRow follows what the row of an item shows.
type sourceRow struct {
	owner *reactive.Owner
	shown platform.SourceListItem
}

// sourceShape is what a list shows as its items open and close: its rows,
// those that have children, and the children of the items it was told of.
type sourceShape struct {
	rows     []uint64
	branches []sourceBranch
	kids     map[uint64][]uint64
}

func newSourceList[T any, K comparable](c *Context, surface platform.SourceListSurface, roots func() []T, key func(T) K, children func(T) []T, item func(T) SourceListItem) *SourceListElement[T, K] {
	b := &sourceList[T, K]{
		e: c.e, key: hashableKey(key), children: children, item: item,
		sel: NewSignal[*Signal[K]](nil), open: NewSignal(NewSet[K]()),
		ids: map[K]uint64{}, told: map[uint64][]uint64{}, rows: map[uint64]*sourceRow{}, pngs: map[image.Image][]byte{},
	}
	b.el = c.add(kindBox).baseStyle(style.AlignSelf(style.Stretch))
	b.n = surface.NewSourceList(b)
	c.e.showSystem(b.el.id, b.n)
	OnCleanup(b.close)
	WatchFunc(func() sourceShape {
		b.roots = roots()
		return b.shape(b.open.Get())
	}, func(s, _ sourceShape) { b.reconcile(s) }, func(x, y sourceShape) bool {
		return slices.Equal(x.rows, y.rows) && slices.Equal(x.branches, y.branches) && maps.EqualFunc(x.kids, y.kids, slices.Equal)
	})
	Effect(func() {
		if sel := b.sel.Get(); sel != nil {
			sel.Get()
			b.choose()
		}
	})
	return &SourceListElement[T, K]{Element: b.el, n: b}
}

// close lets the rows go, as the list's element does.
func (b *sourceList[T, K]) close() {
	for _, r := range b.rows {
		r.owner.Dispose()
	}
	clear(b.rows)
}

// idOf returns the number of it, which its key keeps.
func (b *sourceList[T, K]) idOf(it T) uint64 {
	k := b.key(it)
	id, ok := b.ids[k]
	if !ok {
		b.items = append(b.items, it)
		id = uint64(len(b.items))
		b.ids[k] = id
	} else {
		b.items[id-1] = it
	}
	return id
}

func (b *sourceList[T, K]) itemOf(id uint64) T { return b.items[id-1] }

// shape walks the items that show.
func (b *sourceList[T, K]) shape(open *Set[K]) sourceShape {
	s := sourceShape{kids: map[uint64][]uint64{}}
	var walk func(of uint64, items []T)
	walk = func(of uint64, items []T) {
		ids := make([]uint64, len(items))
		s.kids[of] = ids
		for i, it := range items {
			id := b.idOf(it)
			ids[i] = id
			s.rows = append(s.rows, id)
			kids := b.children(it)
			if kids == nil {
				continue
			}
			in := open.Has(b.key(it))
			s.branches = append(s.branches, sourceBranch{id, in})
			if in {
				walk(id, kids)
			} else {
				// Closed, its children are asked for as it opens.
				s.kids[id] = b.number(kids)
			}
		}
	}
	walk(0, b.roots)
	return s
}

func (b *sourceList[T, K]) number(items []T) []uint64 {
	ids := make([]uint64, len(items))
	for i, it := range items {
		ids[i] = b.idOf(it)
	}
	return ids
}

// reconcile has the list show s: it reloads the items whose children
// changed, all where those at the top did, and opens and closes those the
// app opened and closed, sliding their rows unless all are new.
func (b *sourceList[T, K]) reconcile(s sourceShape) {
	all := false
	if t, ok := b.told[0]; !ok || !slices.Equal(t, s.kids[0]) {
		all = true
		clear(b.told)
		b.n.Reload(0)
	} else {
		for _, id := range slices.Sorted(maps.Keys(b.told)) {
			if id == 0 || b.told[id] == nil {
				continue // forgotten, as what held it was reloaded
			}
			kids, in := s.kids[id]
			if !in {
				// Inside a closed item, or gone.
				kids = b.number(b.children(b.itemOf(id)))
			}
			if !slices.Equal(b.told[id], kids) {
				delete(b.told, id)
				b.n.Reload(id)
			}
		}
	}
	b.n.Update(func() {
		for _, br := range s.branches {
			if b.n.Expanded(br.id) != br.open {
				b.n.Expand(br.id, br.open, !all)
			}
		}
	})
	b.last, b.opened = s.rows, s.branches
	// The rows gone are followed no more.
	showing := make(map[uint64]bool, len(s.rows))
	for _, id := range s.rows {
		showing[id] = true
	}
	for id, r := range b.rows {
		if !showing[id] {
			r.owner.Dispose()
			delete(b.rows, id)
		}
	}
	if all {
		b.selected = 0
	}
	b.choose()
}

// choose has the list choose the item the app's signal says, where it has
// a row.
func (b *sourceList[T, K]) choose() {
	sel := b.sel.Peek()
	if sel == nil {
		return
	}
	want := b.ids[sel.Peek()]
	if !slices.Contains(b.last, want) {
		want = 0
	}
	if want != b.selected || want != 0 {
		b.n.Select(want)
		b.selected = want
	}
}

// Children answers the list (platform.SourceListHandler).
func (b *sourceList[T, K]) Children(id uint64) []uint64 {
	var items []T
	if id == 0 {
		items = b.roots
	} else if items = Untrack(func() []T { return b.children(b.itemOf(id)) }); items == nil {
		return nil
	}
	ids := b.number(items)
	b.told[id] = ids
	return ids
}

// Item describes the row of id, which the list then shows anew as what it
// read changes.
func (b *sourceList[T, K]) Item(id uint64) platform.SourceListItem {
	if r := b.rows[id]; r != nil {
		r.owner.Dispose()
	}
	r := &sourceRow{owner: reactive.NewRoot()}
	b.rows[id] = r
	first := true
	r.owner.Run(func() {
		reactive.NewEffect(func() {
			if !first && !slices.Contains(b.n.Visible(), id) {
				// Out of view: the list asks again once it shows.
				delete(b.rows, id)
				b.n.Forget([]uint64{id})
				return
			}
			row := b.row(b.item(b.itemOf(id)))
			if !first && !sameSourceRow(r.shown, row) {
				b.n.Refresh([]uint64{id}, []platform.SourceListItem{row})
			}
			r.shown = row
		})
	})
	first = false
	return r.shown
}

// row returns the row it describes, for the list, its colors the
// window's theme's, which it follows.
func (b *sourceList[T, K]) row(it SourceListItem) platform.SourceListItem {
	r := platform.SourceListItem{
		Title: it.Title, TitlePrefix: it.TitlePrefix, Bold: it.Bold, Subtitle: it.Subtitle, Symbol: it.Symbol, Template: it.Template,
		Tint: b.color(it.Tint), ImageSize: float64(it.ImageSize), Dimmed: it.Dimmed, Busy: it.Busy,
		Tooltip: it.Tooltip, Group: it.Group,
	}
	if it.Image != nil {
		r.Image = b.png(it.Image)
	}
	if it.SubtitleImage != nil {
		r.SubtitleImage = b.png(it.SubtitleImage)
	}
	for _, badge := range it.Badges {
		r.Badges = append(r.Badges, platform.SourceListBadge{Text: badge.Text, Color: b.color(badge.Color), Bold: badge.Bold, Digits: badge.Digits})
	}
	return r
}

func (b *sourceList[T, K]) color(c style.Color) platform.Color {
	if !c.IsSet() {
		return platform.Color{}
	}
	if c.Themed() {
		c = b.el.c.Theme().Resolve(c)
	}
	return platform.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

// png returns img encoded, once for each image.
func (b *sourceList[T, K]) png(img image.Image) []byte {
	if data, ok := b.pngs[img]; ok {
		return data
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil
	}
	b.pngs[img] = buf.Bytes()
	return buf.Bytes()
}

// sameSourceRow reports whether two rows show alike: the image the same
// one.
func sameSourceRow(a, b platform.SourceListItem) bool {
	same := func(a, b []byte) bool { return len(a) == len(b) && unsafe.SliceData(a) == unsafe.SliceData(b) }
	return a.Title == b.Title && a.TitlePrefix == b.TitlePrefix && a.Bold == b.Bold && a.Subtitle == b.Subtitle &&
		a.ImageSize == b.ImageSize && a.Busy == b.Busy && a.Symbol == b.Symbol && a.Template == b.Template && a.Tint == b.Tint &&
		a.Dimmed == b.Dimmed && a.Tooltip == b.Tooltip && a.Group == b.Group && slices.Equal(a.Badges, b.Badges) &&
		same(a.Image, b.Image) && same(a.SubtitleImage, b.SubtitleImage)
}

// Selected, Expanded, Clicked, Menu, MenuChosen and TabOut hear what the
// user does with the list.
func (b *sourceList[T, K]) Selected(id uint64) {
	b.selected = id
	sel := b.sel.Peek()
	if sel == nil {
		return
	}
	b.e.handle(func() {
		var k K
		if id != 0 {
			k = b.key(b.itemOf(id))
		}
		setByUser(b.e, b.el.id, sel, k)
	})
}

func (b *sourceList[T, K]) Expanded(id uint64, open bool) {
	// AppKit can report a child closing before its parent. Reconciling
	// between those notifications tries to reopen the parent mid-collapse.
	b.pending = append(b.pending, sourceBranch{id, open})
	if len(b.pending) > 1 {
		return
	}
	b.e.ctx.Post(func() {
		pending := b.pending
		b.pending = nil
		if !b.el.Valid() {
			return
		}
		set := b.open.Peek()
		for _, br := range pending {
			set.Set(b.key(b.itemOf(br.id)), br.open)
		}
	})
}

func (b *sourceList[T, K]) Clicked(id uint64) {
	if fn := b.describe(id).OnClick; fn != nil {
		b.e.handle(fn)
	}
}

// describe returns what the app says of id now, following nothing.
func (b *sourceList[T, K]) describe(id uint64) (it SourceListItem) {
	b.e.handle(func() { it = b.item(b.itemOf(id)) })
	return it
}

func (b *sourceList[T, K]) Menu(id uint64) *platform.Menu {
	build := b.describe(id).Menu
	if build == nil {
		return nil
	}
	m := &Menu{e: b.e}
	b.e.handle(func() { build(m) })
	b.menu = nil
	return m.platformMenu(&b.menu)
}

func (b *sourceList[T, K]) MenuChosen(_ uint64, n int) {
	if n >= 1 && n <= len(b.menu) && b.menu[n-1].onClick != nil && !b.menu[n-1].disabled {
		b.e.handle(b.menu[n-1].onClick)
	}
}

func (b *sourceList[T, K]) TabOut(back bool) { b.e.tabFrom(b.el.id, b.el.gen, back) }

// drawSourceRow makes the row of an item where the system has no list of
// its own.
func drawSourceRow(r TreeRow, bitmaps map[image.Image]*Bitmap, item func() SourceListItem) {
	bitmap := func(img image.Image) *Bitmap {
		b := bitmaps[img]
		if b == nil {
			b = NewBitmap(img)
			bitmaps[img] = b
		}
		return b
	}
	row := r.Element()
	row.Tooltip(func() string { return item().Tooltip })
	row.ContextMenu(func(m *Menu) {
		if build := item().Menu; build != nil {
			build(m)
		}
	})
	row.OnClick(func() {
		if fn := item().OnClick; fn != nil {
			fn()
		}
	})
	muted := style.TextColor(style.Palette.TextMuted)
	line := style.Of(style.SingleLine(true), style.MinWidth(0))
	small := func() style.Attr { return style.FontSize(row.c.Theme().FontSize - 2) }
	Dynamic(func() {
		it := item()
		side := float32(16)
		if it.ImageSize > 0 {
			side = it.ImageSize
		}
		Row().Style(style.Align(style.Center), style.Gap(6), style.Grow(1), style.MinWidth(0)).Children(func() {
			switch {
			case it.Group:
			case it.Image != nil:
				Image(bitmap(it.Image)).Style(style.Size(side), style.NoShrink(true))
			case it.Symbol != "":
				// The room of a symbol, which only macOS has.
				Box().Style(style.Size(side), style.NoShrink(true))
			}
			Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				title := style.Attr{}
				if it.Bold || it.Group {
					title = style.FontWeight(600)
				}
				Row().Style(style.MinWidth(0)).Children(func() {
					if it.TitlePrefix != "" && !it.Group {
						// A space at its end keeps its room before the title.
						prefix := it.TitlePrefix
						if cut := strings.TrimRight(prefix, " "); cut != prefix {
							prefix = cut + "\u00a0"
						}
						Text(prefix).Style(muted, style.SingleLine(true), style.NoShrink(true))
					}
					t := Text(it.Title).Style(line, title)
					if it.Group {
						t.Style(small())
					}
					if it.Group || it.Dimmed {
						t.Style(muted)
					}
				})
				if it.Subtitle != "" && !it.Group {
					Row().Style(style.Align(style.Center), style.Gap(4), style.MinWidth(0)).Children(func() {
						if it.SubtitleImage != nil {
							size := it.SubtitleImage.Bounds().Size()
							Image(bitmap(it.SubtitleImage)).Style(style.Width(16*float32(size.X)/float32(max(size.Y, 1))), style.Height(16), style.NoShrink(true))
						}
						Text(it.Subtitle).Style(line, muted, small())
					})
				}
			})
			for _, badge := range it.Badges {
				b := Text(badge.Text).Style(small(), style.SingleLine(true), style.NoShrink(true), muted)
				if badge.Color.IsSet() {
					b.Style(style.TextColor(badge.Color))
				}
				if badge.Bold {
					b.Style(style.FontWeight(600))
				}
			}
			if it.Busy {
				Spinner().Style(style.Size(12), style.NoShrink(true))
			}
		})
	})
}
