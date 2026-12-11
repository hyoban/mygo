package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A diff as high as its lines is as high as they wrap at the width it has,
// not at the one it had, in a column and in a list alike.
func TestDiffFitContentFollowsWidth(t *testing.T) {
	long := strings.Repeat("a long line that wraps ", 12)
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		for name, around := range map[string]func(view func()){
			"column": func(view func()) {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Scroll)).Children(view)
			},
			"list": func(view func()) {
				ui.List([]int{0}, func(i int) int { return i }, func(int, ui.ListRow) { view() }).
					Style(style.Width(style.Fill), style.Height(style.Fill))
			},
		} {
			open := func(width float32) (*DiffState, *tester) {
				d := &DiffState{Old: NewBuffer("one\n" + long + "\ntwo\n"), New: NewBuffer("one\n" + long + "changed\ntwo\n"),
					Layout: layout, Wrap: true, FitContent: true}
				tt := newTester(func() {
					around(func() { DiffView(d).Style(style.Width(style.Fill), style.NoShrink(true)) })
				}, width, 900)
				tt.Frame()
				return d, tt
			}
			d, tt := open(1200)
			for _, width := range []float32{500, 900, 400, 1200} {
				tt.Resize(width, 900)
				for i := 0; tt.FramePending(); i++ {
					if i > 10 {
						t.Fatalf("layout %d in a %s, %v wide: the frames do not settle", layout, name, width)
					}
					tt.Frame()
				}
				want := float32(d.eds[1].view.heights.total())
				if d.Layout != DiffUnified {
					want = max(want, float32(d.eds[0].view.heights.total()))
				}
				if d.height != want {
					t.Errorf("layout %d in a %s, %v wide: %v high, its lines %v", layout, name, width, d.height, want)
				}
			}
		}
	}
}
