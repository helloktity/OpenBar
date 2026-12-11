package main

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The top bar's bar size shows its label on one line, whole, whichever is
// chosen: not wrapped onto two lines (27 pixels tall), not cut to an
// ellipsis (2).
func TestIntervalLabelsStayWhole(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	for _, iv := range intervals {
		a.openSynced(a.symbol, iv.key)
		tt.Frame()
		tt.Frame()
		r, ok := tt.Find(lang.F("顶栏周期 %s", iv.label))
		if !ok {
			t.Fatalf("%s chosen: not on the top bar", iv.label)
		}
		if box := inkBox(tt.Image(), r); box[1] < 8 || box[1] > 20 {
			t.Errorf("%s chosen: it takes %dx%d pixels", iv.label, box[0], box[1])
		}
	}
}

// A bar size on the row that is not the one chosen reads whole as well: it
// is drawn in the regular weight, which can fall back to a wider face than
// the bold's, and a box sized by the bold alone left 1分 reading 1….
func TestUnchosenIntervalLabelsStayWhole(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	a.openSynced(a.symbol, "1h")
	tt.Frame()
	tt.Frame()
	for _, key := range a.set.FavIntervals {
		if key == a.interval {
			continue
		}
		iv, ok := intervalOf(key)
		if !ok {
			continue
		}
		r, ok := tt.Find(onBar(iv))
		if !ok {
			continue
		}
		if box := inkBox(tt.Image(), r); box[0] < int(r.W)-17 || box[1] < 11 || box[1] > 20 {
			t.Errorf("%s not chosen: ink %dx%d in a box %.0f wide", iv.name(), box[0], box[1], r.W)
		}
	}
}

// inkBox is the width and height of what r holds besides its background,
// the color a little in from its left edge.
func inkBox(img *image.RGBA, r ui.Rect) [2]int {
	return inkBoxOn(img, r, img.RGBAAt(int(r.X)+3, (int(r.Y)+int(r.Y+r.H))/2))
}

// inkBoxOn is inkBox on a background known to be bg.
func inkBoxOn(img *image.RGBA, r ui.Rect, bg color.RGBA) [2]int {
	x0, y0, x1, y1 := int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)
	diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	left, right, top, bottom := x1, x0-1, y1, y0-1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if c := img.RGBAAt(x, y); diff(c.R, bg.R)+diff(c.G, bg.G)+diff(c.B, bg.B) > 90 {
				left, right, top, bottom = min(left, x), max(right, x), min(top, y), max(bottom, y)
			}
		}
	}
	return [2]int{max(right-left+1, 0), max(bottom-top+1, 0)}
}

// The starred bar sizes are the top bar's row, the favorites, a
// click from showing; a star in the menu puts one there or takes it off, the
// menu staying open, and a window too narrow for the row folds it back into
// the menu.
func TestStarredIntervalsOnTheBar(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	for _, key := range a.set.FavIntervals {
		iv, _ := intervalOf(key)
		if _, ok := tt.Find(onBar(iv)); !ok {
			t.Fatalf("%s starred, not on the top bar", iv.name())
		}
	}
	click(t, tt, "切换周期")
	if _, ok := tt.Find("常用"); ok {
		t.Fatal("the menu still has a 常用 of its own")
	}
	click(t, tt, "把30分放到顶栏")
	click(t, tt, "把15分从顶栏移除")
	if !a.ivMenu {
		t.Fatal("the menu closed on a star")
	}
	click(t, tt, "切换周期") // closes it, its rows with it
	if _, ok := tt.Find(onBarName("30分")); !ok {
		t.Error("30分 starred, not on the top bar")
	}
	if _, ok := tt.Find(onBarName("15分")); ok {
		t.Error("15分 unstarred, still on the top bar")
	}
	shot(t, tt, "intervals-on-bar")
	click(t, tt, onBarName("30分"))
	if a.interval != "30m" || a.ivMenu {
		t.Fatalf("after a click on 30分: %s, menu open %v", a.interval, a.ivMenu)
	}
	// A window too narrow for the row folds it back into the menu.
	tt.Resize(700, 820)
	for range 8 {
		tt.Frame()
	}
	if _, ok := tt.Find(onBarName("4小时")); ok {
		t.Error("4小时 is still on the top bar of a window 700 wide")
	}
	if a.bar.fold < foldStarred {
		t.Errorf("700 wide, the top bar folds to %d", a.bar.fold)
	}
}

// onBarName is the label a bar size on the top bar answers to: its own, not
// the menu row's.
func onBarName(name string) string { return lang.F("顶栏周期 %s", name) }

// onBar is onBarName of iv.
func onBar(iv interval) string { return onBarName(iv.name()) }

// TestIntervalRowHoldsStill: picking another bar size on the top bar's row
// moves none of them, and the one shown is told by its ink alone, no band
// under it.
func TestIntervalRowHoldsStill(t *testing.T) {
	a := testApp()
	tt := newTester(a, false)
	names := []string{"1分", "5分", "15分", "1小时", "4小时", "日线", "周线"}
	where := func() []ui.Rect {
		var out []ui.Rect
		for _, n := range names {
			r, ok := tt.Find(onBarName(n))
			if !ok {
				t.Fatalf("the row has no %s", n)
			}
			out = append(out, r)
		}
		return out
	}
	before := where()
	click(t, tt, onBarName("5分"))
	if a.interval != "5m" {
		t.Fatalf("the bar size is %s after a click on 5分", a.interval)
	}
	for i, r := range where() {
		if r != before[i] {
			t.Errorf("%s went from %+v to %+v", names[i], before[i], r)
		}
	}
	tt.MoveTo(testPoint(10, 400)) // no hover on the row
	tt.Frame()
	r, _ := tt.Find(onBarName("5分"))
	if got, want := tt.Image().RGBAAt(int(r.X)+2, int(r.Y)+2), paletteFor(false).bg; !near8(got, want, 6) {
		t.Errorf("the bar size shown sits on %v, not the bar's %v", got, want)
	}
}

// TestToolbarHoldsAcrossTabs: going from tab to tab, the names of their
// markets long and short, moves nothing on the bar after the name.
func TestToolbarHoldsAcrossTabs(t *testing.T) {
	a := testApp()
	for _, s := range []string{"1000PEPEUSDT", "SOLUSDT"} {
		a.addTab(tabSettings{Charts: []chartSettings{{Symbol: s, Interval: "1h"}}})
	}
	tt := newTester(a, false)
	var first ui.Rect
	for i := range 3 {
		a.showTab(i)
		tt.Frame()
		tt.Frame()
		r, ok := tt.Find(onBarName("1分"))
		if !ok {
			t.Fatalf("tab %d has no 1分 on the bar", i)
		}
		if i == 0 {
			first = r
		} else if r != first {
			t.Errorf("on %s 1分 is at %+v, on the first tab at %+v", a.symbol, r, first)
		}
	}
}
