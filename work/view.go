package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

const (
	titleBarHeight = 44 // the toolbar's, under the tabs
	topChrome      = tabBarHeight + titleBarHeight
	watchW         = 380 // the watchlist's column on the right, as it starts
	watchMinW      = 280 // and as narrow and wide as it drags
	watchMaxW      = 640
	chartMinW      = 360 // the charts beside it at the narrowest
	amountMinW     = 340 // a row this wide shows the move in price too
	detailMinH     = 120 // the market's detail under the watchlist, as low and high as it drags
	detailMaxH     = 320
	watchMinH      = 120 // its band under the charts at the lowest
	watchCellW     = 300 // a market's row in the band at the narrowest
	watchFoldW     = 14  // the strip a folded column leaves, and the button on its edge
	chartMinH      = 200 // the charts over the band at the lowest
	notch          = 99  // DIPs a wheel notch scrolls on Windows: 3 lines of 33
	zoomPerNotch   = 1.12
	axisDrag       = 150 // DIPs dragged down the price axis to widen the prices e times
)

// The watchlist's columns of numbers.
const priceColW, amountColW, pctColW = 92, 70, 64
const watchRemovePad = 22

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte("<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16' fill='none' stroke='currentColor' stroke-width='1.4' stroke-linecap='round' stroke-linejoin='round'>" + body + "</svg>"))
}

var (
	candleIcon = svg("<path d='M5 1.5v13M11 3v10'/><rect x='3' y='4.5' width='4' height='6.5' rx='.6' fill='currentColor'/><rect x='9' y='6' width='4' height='4.5' rx='.6'/>")
	searchIcon = svg("<circle cx='7' cy='7' r='4.5'/><path d='m10.5 10.5 3.5 3.5'/>")
	clearIcon  = svg("<path d='m4 4 8 8M12 4l-8 8'/>")
	powerIcon  = svg("<path d='M8 1.5v6'/><path d='M4.6 4.6a5 5 0 1 0 6.8 0'/>")
	latestIcon = svg("<path d='m4 4 4 4-4 4M9 4l4 4-4 4'/>")

	// The chart's bottom controls: a bar less, a bar more, either way through
	// the bars, and back to the newest.
	minusIcon       = svg("<path d='M3.5 8h9'/>")
	scrollLeftIcon  = svg("<path d='M9.5 3 4.5 8l5 5'/>")
	scrollRightIcon = svg("<path d='m6.5 3 5 5-5 5'/>")
	resetIcon       = svg("<path d='M13 8A5.6 5.6 0 1 1 11.3 3.8'/><path d='M13.6 1 13 5.2 8.9 3.9z' fill='currentColor' stroke='none'/>")
)

func (a *application) render(c *ui.Context) {
	c.SetZoom(float32(a.uiZoom()))
	a.winW, _ = c.Size()
	theme := *c.Theme()
	k := paletteFor(theme.Dark)
	k.up, k.down = a.set.Chart.Up.or(k.up), a.set.Chart.Down.or(k.down)
	k = k.withInk(&a.set.Chart, a.set.Chart.Background.or(k.bg))
	k.apply(&theme)
	c.SetTheme(&theme)
	a.pal = k
	t := &theme
	a.cell = a.activeCell()
	a.syncBooks()
	a.replayShortcuts(c) // window-wide: declared before anything is built in
	a.drawingShortcuts(c)
	a.zoomShortcuts(c)
	a.navShortcuts(c)
	// The shortcuts heard whether the search box had the focus last frame;
	// this one says so again only where it builds the box, which the
	// symbol search closed, or the watchlist hidden, does not.
	a.qb.focused = false
	ui.Column(c).FillWidth().FillHeight().Background(k.bg).Children(func() {
		a.tabBar(c, t, k)
		a.toolbar(c, t, k)
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			if a.set.DrawTools {
				a.toolsColumn(c, t, k)
			}
			ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
				a.chartArea(c, t, k)
				a.syncLiqs()
				a.strategySignalHook()
				a.bottomBar(c, t, k)
				if a.set.Chart.Watchlist == "bottom" {
					a.watchBandView(c, t, k)
				}
			})
			if a.set.OrderBook {
				a.orderBookPanel(c, t, k)
			}
			if a.set.GEX {
				a.gexPanel(c, t, k)
			}
			if a.set.Chart.Watchlist == "" {
				a.watchlist(c, t, k)
				if !a.set.Chart.WatchFolded {
					a.watchEdgeButton(c, t, k)
				}
			}
		})
		// The moves of the watchlist's markets and the headline's, the list
		// shown or not.
		a.askDayOpens(append(append(a.watchedSymbols(), a.symbol), a.tabSymbols()...))
		a.askExtended(a.symbol)
		a.symbolSearch(c, t, k)
		a.intervalQuick(c, t, k)
		a.alertsDialog(c, t, k)
		a.gotoDialog(c, t, k)
		a.settingsDialog(c, t, k)
		a.indicatorsDialog(c, t, k)
		a.indicatorDialog(c, t, k)
		a.drawingDialog(c, t, k)
		a.treeDialog(c, t, k)
		a.editorDialog(c, t, k)
		a.intradayDialog(c, t, k)
		a.paperReportDialog(c, t, k)
		a.strategyDialog(c, t, k)
		a.autoDialog(c, t, k)
		a.screenerDialog(c, t, k)
		a.notesDialog(c, t, k)
		a.tradingDialog(c, t, k)
		a.realTradingDialog(c, t, k)
	})
	// What clicks in this frame do to the lists it was built from, now that
	// it is built; and a frame to show it.
	if len(a.later) > 0 {
		later := a.later
		a.later = nil
		for _, f := range later {
			f()
		}
		c.Invalidate()
	}
}

// The top bar's folds, each taking more off it so that it fits with
// dragRoom left empty: the words of 指标, 警报 and 回放, then the stream's
// state but its dot, the drawings' undo and redo, and a future's ETH and
// RTH but the one chosen; last the row of starred bar sizes: what the user
// asked to have there goes after the rest.
const (
	foldWords = 1 + iota
	foldMore
	foldStarred
)

// barFit is how far the top bar folds, from the widths its buttons took in
// the frames before: need[f] is what they took folded f, 0 till seen.
type barFit struct {
	fold, shown int
	need        [foldStarred + 1]float32
}

// fit folds the bar as far as it needs to in room, and no further.
func (b *barFit) fit(room float32) {
	for b.fold < foldStarred && b.need[b.fold] > 0 && b.need[b.fold]+dragRoom > room {
		b.fold++
	}
	for b.fold > 0 && b.need[b.fold-1]+dragRoom <= room {
		b.fold--
	}
}

// toolbar sits under the tabs, the title bar: the market, the bar sizes and
// the stream's state.
func (a *application) toolbar(c *ui.Context, t *ui.Theme, k palette) {
	a.bar.fit(a.winW)
	var left, right ui.Element
	ui.Row(c).FillWidth().Height(titleBarHeight).Shrink(0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(k.line).Children(func() {
		// No name or logo: the room goes to the market.
		left = ui.Row(c.Key("bar-left")).FillHeight().Shrink(0).AlignItems(ui.Center)
		left.Children(func() { a.toolbarLeft(c, t, k) })
		// The room to drag the window by: fit keeps dragRoom of it.
		ui.Box(c).Grow(1).FillHeight().DragWindow()
		right = ui.Row(c.Key("bar-right")).FillHeight().Shrink(0).AlignItems(ui.Center)
		right.Children(func() {
			a.updateBadge(c, t, k)
			a.snapshotButton(c, t, k)
			a.watchButton(c, t, k)
			a.gearButton(c, t, k)
			a.status(c, t, k)
		})
	})
	// The widths are the last frame's, built folded as it was then.
	if l, r := left.Bounds(), right.Bounds(); l.W > 0 && r.W > 0 {
		a.bar.need[a.bar.shown] = l.W + r.W
	}
	if a.bar.shown != a.bar.fold {
		a.bar.shown = a.bar.fold
		c.Invalidate()
	}
}

// toolbarLeft is the top bar from the market to the undo and redo.
func (a *application) toolbarLeft(c *ui.Context, t *ui.Theme, k palette) {
	a.headline(c, t, k)
	divider(c, k)
	a.intervalBar(c, t, k)
	divider(c, k)
	a.chartTypeButton(c, t, k)
	divider(c, k)
	if hasSessions(a.symbol) { // ETH or RTH
		a.sessionButtons(c, t, k)
		divider(c, k)
	} else if in, _ := market.InstrumentOf(a.symbol); market.IsEastmoney(a.symbol) && !in.Index { // 前复权 or 不复权
		a.adjustButtons(c, t, k)
		divider(c, k)
	}
	a.indicatorsButton(c, t, k)
	a.alertsButton(c, t, k)
	a.replayButton(c, t, k)
	a.toolsButton(c, t, k)
	a.layoutButton(c, t, k)
	if a.bar.fold < foldMore {
		a.undoButtons(c, t, k)
	}
	a.favTopBar(c, t, k)
}

// dragRoom is the least of the top bar left empty to drag the window by.
const dragRoom = 80

func divider(c *ui.Context, k palette) { ui.Box(c).Width(1).Height(20).Shrink(0).Background(k.line) }

// uiZoom is how much the window's content is zoomed, 1 for none.
func (a *application) uiZoom() float64 { return cmp.Or(a.set.Chart.Zoom, 1) }

// zoom zooms the window a step in, for dir 1, out for -1, or back to its
// size for 0, as ⌘= ⌘- and ⌘0 do in a browser.
func (a *application) zoom(dir int) {
	for _, c := range a.allCells() { // their glides' points are in the DIPs of the zoom before
		c.glide = glide{}
	}
	a.set.Chart.Zoom = zoomed(a.set.Chart.Zoom, dir)
	a.save()
}

// zoomShortcuts are the zoom's keys. On macOS the menu's 放大, 缩小 and 实际大小
// take them first; on Windows, with no menu, these do.
func (a *application) zoomShortcuts(c *ui.Context) {
	for _, s := range []struct {
		mods ui.Modifiers
		key  ui.Key
		dir  int
	}{{ui.Cmd, ui.KeyEqual, 1}, {ui.Cmd | ui.Shift, ui.KeyEqual, 1}, {ui.Cmd, ui.KeyMinus, -1}, {ui.Cmd, ui.Key0, 0}} {
		c.OnWindowShortcut(s.mods, s.key, func() { a.zoom(s.dir) })
	}
}

// lastPrice is the chart's market's last price, the price its move counts
// from (the day's open or the last close) and the move as a fraction, as
// the top bar and the market's detail show them: the market's now, in a
// replay too.
func (a *application) lastPrice() (last, from, chg float64, ok, moved bool) {
	q, hasQ := a.quotes[a.symbol]
	last, ok = q.Last, hasQ
	if bars := a.live(); len(bars) > 0 && (!hasQ || a.fresherThanQuote(bars[len(bars)-1])) {
		last, ok = bars[len(bars)-1].C, true
	}
	chg, moved = a.change(a.symbol, q)
	return last, q.Last / (1 + chg), chg, ok, moved && hasQ
}

// fresherThanQuote is whether b, the chart's newest bar, is closer to the
// moment than the market's quote: in the regular hours only, not once they
// are over. A CME future's regular hours stop at 16:15; a US stock's last
// hour leaves out the closing auction (AVGO's 15:30 hour closed at 316.91,
// its day at 317.18), and its pre-market's and after-hours' bars are not
// its regular price.
func (a *application) fresherThanQuote(b market.Bar) bool {
	if a.rth() {
		return false
	}
	if !market.IsUSStock(a.symbol) {
		return true
	}
	if _, ext := a.extQuote(a.symbol); ext {
		return false
	}
	return a.intervalMs() >= 86_400_000 || market.USSession(b.T) == market.SessionRegular
}

// headline is the market's code on the top bar: a click
// opens the symbol search, the ⊕ beside it adds a market to compare with.
// What it is, where it trades and its last price are in the chart's legend,
// which says them once.
func (a *application) headline(c *ui.Context, t *ui.Theme, k palette) {
	base, _ := a.names(a.symbol)
	ui.Row(c).Shrink(0).Gap(6).Padding(0, 14, 0, 6).AlignItems(ui.Center).Children(func() {
		name := ui.Row(c.Key("headline-symbol")).Shrink(0).Height(28).PaddingX(6).Gap(5).Radius(6).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label(lang.T("切换品种")).Tooltip(lang.F("切换品种（%sK）", cmdKey))
		if name.Hovered() {
			name.Background(k.hover)
		}
		name.Children(func() {
			ui.Text(c, base).FontSize(15).FontWeight(700).SingleLine().Shrink(0)
			ui.Icon(c, chevronIcon).Size(9, 9).Shrink(0).Rotate(90).TextColor(t.TextMuted)
		})
		if name.Clicked() {
			a.openSymSearch("")
		}
		plus := ui.ButtonBase(c.Key("headline-compare")).Size(24, 24).Shrink(0).Center().Radius(4).
			Cursor(ui.CursorPointer).Label(lang.T("对比")).Tooltip(lang.T("对比或叠加品种"))
		ink := t.TextMuted
		switch {
		case a.symSearch && a.symSearchCompare || len(a.compares) > 0:
			plus.Background(k.chosen)
			ink = k.accent
		case plus.Hovered():
			plus.Background(k.hover)
			ink = t.Text
		}
		plus.Children(func() { ui.Icon(c, compareIcon).Size(16, 16).TextColor(ink) })
		if plus.Clicked() {
			a.openCompareSearch()
		}
		a.currentWatchButton(c, t, k)
	})
}

// sessionButtons choose a future's or a US stock's trading hours, as
// TradingView's ETH and RTH do: a future's whole electronic session or
// 9:30 to 16:15 New York time; a stock's 4:00 to 20:00 with the pre-market
// and the after-hours, or 9:30 to 16:00. Days and weeks are the same either
// way.
func (a *application) sessionButtons(c *ui.Context, t *ui.Theme, k palette) {
	daily := a.intervalMs() >= 86_400_000
	ny, _ := time.LoadLocation("America/New_York")
	open := time.Now().In(ny)
	open = time.Date(open.Year(), open.Month(), open.Day(), 9, 30, 0, 0, ny)
	local := func(d time.Duration) string {
		return open.In(time.Local).Format("15:04") + "–" + open.Add(d).In(time.Local).Format("15:04")
	}
	rth := &a.set.FuturesRTH
	ethTip := lang.T("全时段：CME 电子盘整个交易时段，纽约时间 18:00 到第二天 17:00")
	rthTip := lang.F("常规时段：纽约时间 9:30–16:15（你这里 %s），和 TradingView 的 RTH 一样", local(6*time.Hour+45*time.Minute))
	stock := market.IsUSStock(a.symbol)
	stockRTH := !a.set.StocksETH
	if stock {
		rth = &stockRTH
		ethTip = lang.T("延长时段：加上纽约时间 4:00–9:30 的盘前和 16:00–20:00 的盘后，盘前盘后底色不同（雅虎没有 20:00 到 4:00 的夜盘）")
		rthTip = lang.F("常规时段：纽约时间 9:30–16:00（你这里 %s）", local(6*time.Hour+30*time.Minute))
	}
	opts := [2]pairOption{{"ETH", ethTip, false}, {"RTH", rthTip, true}}
	if a.pairButtons(c, t, k, *rth, opts, daily, lang.T("日线和周线不分时段，两种都一样")) {
		if stock {
			a.set.StocksETH = !a.set.StocksETH
		} else {
			a.set.FuturesRTH = !a.set.FuturesRTH
		}
		a.save()
		a.reopen(hasSessions)
	}
}

// adjustButtons choose how an A share's or a Hong Kong stock's days, weeks
// and months are priced: adjusted for dividends and splits from the newest
// back (前复权), as Chinese apps show them, or as traded. Minutes are as
// traded either way, and an index is never adjusted.
func (a *application) adjustButtons(c *ui.Context, t *ui.Theme, k palette) {
	opts := [2]pairOption{
		{lang.T("前复权"), lang.T("前复权：按分红送转从最新一根往前调整日线、周线和月线，国内行情软件默认如此"), false},
		{lang.T("不复权"), lang.T("不复权：日线、周线和月线是当时实际成交的价格"), true},
	}
	if a.pairButtons(c, t, k, a.set.Unadjusted, opts, a.intervalMs() < 86_400_000, lang.T("分钟和小时 K 线本来就不复权，两种都一样")) {
		a.set.Unadjusted = !a.set.Unadjusted
		a.save()
		a.reopen(market.IsEastmoney)
	}
}

// pairOption is one of the two values pairButtons switches a setting
// between: its label and tip, shown as they are.
type pairOption struct {
	label, tip string
	on         bool
}

// pairButtons are two buttons on the top bar switching a setting, now cur,
// between opts, as ETH and RTH do: folded, the one chosen only, a click
// switching to the other; off, both greyed, offTip saying why. It says
// whether a click switched it.
func (a *application) pairButtons(c *ui.Context, t *ui.Theme, k palette, cur bool, opts [2]pairOption, off bool, offTip string) (switched bool) {
	folded := a.bar.fold >= foldMore
	ui.Row(c).Shrink(0).Gap(2).Padding(0, 10).AlignItems(ui.Center).Children(func() {
		for _, o := range opts {
			chosen := cur == o.on
			if folded && !chosen {
				continue
			}
			b := ui.ButtonBase(c.Key("session-" + o.label)).Height(28).PaddingX(8).Center().Radius(4).Label(o.label)
			if off {
				b.Disabled(true).Tooltip(offTip)
			} else {
				b.Cursor(ui.CursorPointer).Tooltip(o.tip)
			}
			col := t.TextMuted
			switch {
			case chosen && !off:
				b.Background(k.chosen)
				col = k.accent
			case b.Hovered() && !off:
				b.Background(k.hover)
			}
			if off {
				col = col.Alpha(0.5)
			}
			w, _ := c.MeasureText(0, ui.Span{Text: o.label, Size: 12, Weight: 600})
			b.Children(func() {
				ui.Text(c, o.label).FontSize(12).FontWeight(600).TextColor(col).SingleLine().Width(max(28, float32(math.Ceil(float64(w)))+1)).TextAlign(ui.Center)
			})
			if b.Clicked() && (!chosen || folded) && !off {
				switched = true
			}
		}
	})
	return switched
}

func (a *application) status(c *ui.Context, t *ui.Theme, k palette) {
	text, col := a.streamState(t, k)
	if a.replay.active { // the chart is not the market as it is: never to be taken for it
		text, col = lang.T("回放中"), k.amber
	}
	// Folded, its dot only, its word told on hover and to a screen reader.
	folded := a.bar.fold >= foldMore
	row := ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Justify(ui.End).Padding(0, 14, 0, 0)
	if !folded {
		row.Width(84)
	} else {
		row.Height(28).Padding(0, 14, 0, 8).Label(text).Tooltip(text)
	}
	row.Children(func() {
		ui.Box(c).Size(7, 7).Radius(3.5).Background(col)
		if !folded {
			ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
	})
	if d := a.delay(); d > 0 {
		row.Tooltip(lang.F("%s的行情免费的都晚 %d 分钟：价格是交易所的真实成交，只是晚到", lateWhat(a.symbol), int(d.Minutes())))
	}
}

// streamState is how the chart's prices come, in a word and a color: 实时,
// 晚 10 分, 连接中.
func (a *application) streamState(t *ui.Theme, k palette) (string, ui.Color) {
	text, col := lang.T("连接中"), k.muted
	switch {
	case a.err != "":
		text, col = lang.T("加载失败"), k.down
	case a.stream == live && a.delay() > 0:
		text, col = lang.F("晚 %d 分", int(a.delay().Minutes())), k.amber
	case a.stream == live:
		text, col = lang.T("实时"), paletteFor(t.Dark).up // green whichever way the bars are colored
	case a.stream == reconnecting:
		text, col = lang.T("重连中"), k.amber
	}
	return text, col
}

// chartArea is the charts as the layout has them.
func (a *application) chartArea(c *ui.Context, t *ui.Theme, k palette) {
	area := ui.Box(c.Key("chart-area")).Grow(1).FillWidth().MinHeight(0)
	a.area = area.Bounds()
	// The pointer is over the charts only with nothing on top of them: a
	// dialog's backdrop takes the hover, though the pointer is inside them.
	a.onCharts = area.Hovered()
	area.Children(func() {
		a.charts(c, t, k, area)
		// Over all the charts, once: the bar of favorite tools and the
		// notices of the indicators folder.
		a.favBar(c, t, k)
		a.noticeBar(c, t, k)
	})
}

// cellBox is a chart of the layout, in its box: the chart drawn by
// drawChart, with the messages and the button to the newest bar on top of it.
// It reports whether the pointer went down outside it since the last frame.
func (a *application) cellBox(c *ui.Context, t *ui.Theme, k palette, i int, box ui.Element) (outside bool) {
	a.on(a.cells[i], func() {
		a.seekPending()
		if st := &a.set.Chart; st.Scale != a.scaleMode { // the prices refit on another scale
			a.scaleMode, a.scale = st.Scale, prices{}
			if !a.editing && st.Scale != "percent" {
				a.compareAutoPct = false
			}
		}
		if h := a.home(); h != a.homeShown { // more or less room on the right: resting there, follow it
			if a.view.offset == a.homeShown {
				a.view.offset = h
			}
			a.homeShown = h
		}
		if a.glideStep(c.Now(), c.Preferences().ReduceMotion) {
			c.Invalidate()
		}
		box.Clip().Children(func() {
			a.chart(c, t, k)
			a.cellFrame(c, k, i, box.Hovered())
		})
		outside = box.PressedOutside()
		a.loadOlder()
		a.syncFootprint()
		a.syncDerivs()
		a.syncLiqMap()
		a.syncSpotPerp()
	})
	return outside
}

// chart is the chart itself and, as its siblings on top so that they take
// their own clicks, the messages, the button to the newest bar and the
// switch for scaling the prices automatically.
func (a *application) chart(c *ui.Context, t *ui.Theme, k palette) {
	box := ui.Box(c.Key("chart")).FillWidth().FillHeight()
	hx, hy, in := box.PointerPosition()
	over := in && a.onCharts
	a.bounds = box.Bounds()
	cursor := ui.CursorCrosshair
	// The system's hands are big, the more so with the pointer made larger
	// in its settings: on a grip, dragging a drawing and panning, the
	// pointer hides and the chart draws a dot where it is, as TradingView's
	// dot cursor. Dragged off the chart, it is the arrow.
	dot := false
	switch {
	case a.drag == dragSep || a.drag == dragNone && over && len(a.bars) > 0 && a.sepAt(hy) >= 0:
		cursor = ui.CursorResizeRow
	case a.drag == dragDrawing || a.drag == dragChart && math.Hypot(float64(hx-a.pressX), float64(hy-a.pressY)) > 3:
		dot = true
	case a.drag == dragAxis || a.drag == dragPaneAxis || (len(a.bars) > 0 && hx > a.plotW && hy < a.boxH-timeH):
		cursor = ui.CursorResizeNS
	case len(a.bars) == 0 || hx > a.plotW:
		cursor = ui.CursorDefault
	case a.tool == "" && a.creating == nil && over && hy < a.plotH && a.mapReady():
		if d, h := a.hitDrawing(a.mapper(), hx, hy); h >= 0 {
			dot = true
		} else if d != nil {
			cursor = ui.CursorPointer
		}
	}
	if dot {
		cursor = ui.CursorNone
		if !in {
			cursor, dot = ui.CursorDefault, false
		}
	}
	cl := a.cell // the handlers run once the frame is built
	box.Cursor(cursor).
		HandleInput(func(ev ui.InputEvent) bool {
			return a.onCell(cl, func() bool {
				if ev.Kind == ui.InputPointerDown {
					a.menuPrice = math.NaN()
					if ev.X >= 0 && ev.X < a.plotW && ev.Y >= 0 && ev.Y < a.plotH && a.shown.hi > a.shown.lo {
						a.menuPrice = a.roundPrice(a.symbol, a.shown.at(ev.Y, a.axis))
					}
				}
				was := a.view
				took := a.chartInput(ev)
				if a.view != was {
					a.syncTime()
				}
				return took
			})
		}).
		ContextMenu(func(m *ui.Menu) { a.on(cl, func() { a.chartMenu(m, a.menuPrice) }) }).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.on(cl, func() { a.drawChart(p, r, k, hx, hy, over) })
			if dot {
				pointerDot(p, r.X+hx, r.Y+hy, k)
			}
		})
	switch {
	case len(a.bars) == 0 && a.err != "":
		overlay(c).Children(func() {
			ui.Text(c, lang.T("K 线没加载上")).FontSize(15).FontWeight(600)
			ui.Text(c, a.err).FontSize(12).TextColor(t.TextMuted).MaxWidth(520).TextAlign(ui.Center)
			if ui.Button(c, lang.T("重试")).Clicked() {
				a.open(a.symbol, a.interval)
			}
			if market.IsCnFuture(a.symbol) && ui.Button(c, lang.T("填写快期账号")).Clicked() {
				a.openSettingsPage("数据源")
			}
		})
	case len(a.bars) == 0:
		base, _ := a.names(a.symbol)
		overlay(c).Children(func() {
			ui.Text(c, lang.F("正在加载 %s …", base+a.after(a.symbol))).FontSize(13).TextColor(t.TextMuted)
		})
	case a.view.offset < -1:
		a.latestButton(c, k)
	}
	if len(a.bars) > 0 {
		a.zoomBar(c, k, hx, hy, over)
		a.legends(c, t, k, a.legendBar(hx, hy, over))
		a.scaleButtons(c, k, over && hx > a.plotW)
		a.drawingBar(c, t, k)
		a.plusButton(c, k, hx, hy, over)
		a.replayBar(c, t, k)
		a.paperBar(c, t, k)
		a.realTradingBar(c, t, k)
		a.realTradingOverlay(c, t, k)
	}
	if a.older {
		ui.Text(c, lang.T("正在加载更早的 K 线…")).Absolute().Left(14).Bottom(timeH + 10).FontSize(12).TextColor(t.TextMuted).PassThrough()
	}
}

// pointerDot is the pointer where it hides over the chart: a small dot,
// ringed in the background to show on lines and candles.
func pointerDot(p *ui.Painter, x, y float32, k palette) {
	p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, k.bg, 4)
	p.Fill(ui.Rect{X: x - 2.75, Y: y - 2.75, W: 5.5, H: 5.5}, k.text, 2.75)
}

// noticeBar shows, above the time axis, what came into the indicators
// folder, for a few seconds each, and, till they save, that the settings
// did not.
func (a *application) noticeBar(c *ui.Context, t *ui.Theme, k palette) {
	const stay = 8 * time.Second
	a.notices = slices.DeleteFunc(a.notices, func(n notice) bool { return time.Since(n.at) > stay })
	if len(a.notices) == 0 && a.saveErr == "" {
		return
	}
	ui.Column(c.Key("notices")).Absolute().Left(0).Right(axisW).Bottom(timeH + 52).AlignItems(ui.Center).Gap(6).PassThrough().Children(func() {
		if a.saveErr != "" {
			ui.Row(c.Key("save-failed")).Height(34).Padding(0, 14).AlignItems(ui.Center).MaxWidth(640).
				Radius(6).Background(k.field).Border(1, k.down).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
				ui.Text(c, lang.F("设置没存上，正在重试；现在关掉会丢掉刚才的改动：%s", a.saveErr)).FontSize(12).SingleLine().MinWidth(0).Shrink(1)
			})
		}
		for i, n := range a.notices {
			ui.Row(c.Key(fmt.Sprintf("notice-%d", i))).Height(34).Padding(0, 6, 0, 14).Gap(8).AlignItems(ui.Center).MaxWidth(640).
				Radius(6).Background(k.field).Border(1, k.line).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
				ui.Text(c, n.text).FontSize(12).SingleLine().MinWidth(0).Shrink(1)
				if n.edit != "" && ui.Button(c, lang.T("去改")).Clicked() {
					key := n.edit
					a.later = append(a.later, func() { a.openEditor(key, "") })
				}
				if legendButton(c, t, k, fmt.Sprintf("notice-close-%d", i), "关闭提示", clearIcon).Clicked() {
					a.later = append(a.later, func() { a.notices = slices.DeleteFunc(a.notices, func(m notice) bool { return m.at == n.at }) })
				}
			})
		}
	})
	if len(a.notices) > 0 {
		c.After(stay - time.Since(a.notices[0].at) + 10*time.Millisecond)
	}
}

func overlay(c *ui.Context) ui.Element {
	return ui.Column(c).Absolute().Top(0).Left(0).Right(axisW).Bottom(timeH).AlignItems(ui.Center).Justify(ui.Center).Gap(10)
}

func (a *application) latestButton(c *ui.Context, k palette) {
	b := ui.Row(c.Key("latest")).Absolute().Right(axisW + 14).Bottom(timeH + 14).Height(28).PaddingX(12).Gap(6).
		AlignItems(ui.Center).Radius(14).Cursor(ui.CursorPointer).Label(lang.T("回到最新"))
	bg := k.label
	if b.Hovered() {
		bg = k.accent
	}
	b.Background(bg).Children(func() {
		ui.Text(c, lang.T("回到最新")).FontSize(12).TextColor(k.onLabel)
		ui.Icon(c, latestIcon).Size(12, 12).TextColor(k.onLabel)
	})
	if b.Clicked() {
		a.view.offset = a.home()
		a.syncTime()
	}
}

// scaleButtons, in the corner under the price axis, are TradingView's A and
// L: 自动 fits the prices to the bars in sight or holds them where they are,
// 对数 switches the log scale. Unless the settings say otherwise they show
// while the pointer is on the price axis (near) or on them.
func (a *application) scaleButtons(c *ui.Context, k palette, near bool) {
	st := &a.set.Chart
	if st.Buttons == "never" {
		return
	}
	var auto, log ui.Element
	buttons := ui.Row(c.Key("scale-buttons")).Absolute().Right(3).Bottom((timeH - 20) / 2).Width(axisW - 6).Height(20).Gap(2)
	buttons.Children(func() {
		auto = cornerButton(c, k, "自动", "价格轴跟着 K 线自动缩放", !a.scale.manual)
		log = cornerButton(c, k, "对数", "对数坐标", st.Scale == "log")
	})
	if st.Buttons == "" && !near && !auto.Hovered() && !log.Hovered() {
		buttons.Opacity(0)
	}
	if auto.Clicked() {
		if a.scale.manual {
			a.scale = prices{}
		} else {
			a.manualScale()
		}
	}
	if log.Clicked() {
		st.Scale = map[bool]string{true: "", false: "log"}[st.Scale == "log"]
		a.clearCompareAutoPct()
		a.save()
	}
}

// The chart's bottom controls: chips 20 square with 3 cut
// corners, two of them a pair 5 apart, the pairs 10 apart, 10 above the
// time axis, centred on the plot.
const (
	zoomChip = 20
	zoomPair = 5
	zoomGap  = 10
	zoomBarW = 5*zoomChip + 2*zoomPair + 2*zoomGap
	zoomBarB = timeH + 10 // the bar's bottom, over the chart's
	// How far around the whole bar the pointer still brings it out: a
	// rectangle a ring or so wider than the bar itself.
	zoomBarSlack = 12
)

// zoomBar is the row of controls in the middle of the chart's bottom:
// zoom out and in around the middle of the plot, a scroll a
// bar either way through the bars, and back to the newest at the default
// zoom. It shows while the pointer is on it and the ring around it, and not
// otherwise.
func (a *application) zoomBar(c *ui.Context, k palette, hx, hy float32, over bool) {
	bars, _ := a.displayBars()
	n := len(bars)
	if n == 0 || a.plotW < zoomBarW+8 { // no room for it on a narrow chart
		return
	}
	left := (a.plotW - zoomBarW) / 2
	var out, in, back, on, reset ui.Element
	bar := ui.Row(c.Key("zoom-bar")).Absolute().Left(left).Bottom(zoomBarB).Height(zoomChip).
		Gap(zoomGap).AlignItems(ui.Center).PassThrough()
	bar.Children(func() {
		ui.Row(c.Key("zoom-zoom")).Height(zoomChip).Gap(zoomPair).PassThrough().Children(func() {
			out = a.zoomBarButton(c, k, "out", "缩小图表", minusIcon)
			in = a.zoomBarButton(c, k, "in", "放大图表", plusIcon)
		})
		ui.Row(c.Key("zoom-pan")).Height(zoomChip).Gap(zoomPair).PassThrough().Children(func() {
			back = a.zoomBarButton(c, k, "back", "向左滚动", scrollLeftIcon)
			on = a.zoomBarButton(c, k, "on", "向右滚动", scrollRightIcon)
		})
		reset = a.zoomBarButton(c, k, "reset", "重置图表", resetIcon)
	})
	// Only the bar and the ring around it brings it out, not the chart.
	top, bottom := a.boxH-zoomBarB-zoomChip, a.boxH-zoomBarB
	onBar := over &&
		hx >= left-zoomBarSlack && hx <= left+zoomBarW+zoomBarSlack &&
		hy >= top-zoomBarSlack && hy <= bottom+zoomBarSlack
	if !onBar && !out.Hovered() && !in.Hovered() && !back.Hovered() && !on.Hovered() && !reset.Hovered() {
		bar.Hidden(true)
		return
	}
	// The chart whose buttons are pressed is the one acted on, as a press
	// on the chart itself makes it.
	inClick, outClick := in.Clicked(), out.Clicked()
	backClick, onClick, resetClick := back.Clicked(), on.Clicked(), reset.Clicked()
	if !inClick && !outClick && !backClick && !onClick && !resetClick {
		return
	}
	a.setActive(slices.Index(a.cells, a.cell))
	switch {
	case inClick:
		a.view.zoom(zoomPerNotch, a.plotW/2, a.plotW, n, a.widest())
	case outClick:
		a.view.zoom(1/zoomPerNotch, a.plotW/2, a.plotW, n, a.widest())
	case backClick:
		a.view.pan(a.view.spacing) // a bar back
	case onClick:
		a.view.pan(-a.view.spacing)
	case resetClick:
		a.resetView()
		c.Invalidate()
		return
	}
	a.clampView(&a.view, a.plotW, n)
	a.syncTime()
	c.Invalidate()
}

// zoomBarButton is one control of zoomBar: a chip with an icon, named on
// hover.
func (a *application) zoomBarButton(c *ui.Context, k palette, key, label string, icon *ui.SVG) ui.Element {
	b := ui.ButtonBase(c.Key("zoom-"+key)).Size(zoomChip, zoomChip).Shrink(0).Center().Radius(3).
		Background(k.chip).Cursor(ui.CursorPointer).Label(lang.T(label)).Tooltip(lang.T(label))
	if b.Hovered() {
		b.Background(k.chip.Mix(k.text, 0.1))
	}
	return b.Children(func() { ui.Icon(c, icon).Size(13, 13).TextColor(k.text) })
}

func cornerButton(c *ui.Context, k palette, text, tip string, on bool) ui.Element {
	key, text := text, lang.T(text)
	b := ui.ButtonBase(c.Key("corner-" + key)).Grow(1).FillHeight().Center().Radius(4).Cursor(ui.CursorPointer).Label(text).Tooltip(lang.T(tip))
	col := k.muted
	switch {
	case on:
		col = k.accent
		b.Background(k.chosen)
	case b.Hovered():
		b.Background(k.hover)
	}
	return b.Children(func() { ui.Text(c, text).FontSize(12).FontWeight(500).TextColor(col).SingleLine() })
}

// chartMenu is the chart's right-click menu; price is where it was
// right-clicked on the candles, NaN elsewhere. The items have IDs, as
// Chosen matches by place and label without one, and the rows before
// them come and go with the price and the layout.
func (a *application) chartMenu(m *ui.Menu, price float64) {
	st := &a.set.Chart
	if !math.IsNaN(price) && m.Item(lang.F("复制价格 %s", a.commaPrice(a.symbol, price))).ID("copy-price").Chosen() {
		a.copyText(a.priceText(a.symbol, price))
	}
	if m.Item(lang.T("重置图表")).ID("reset").Chosen() {
		a.resetView()
	}
	if m.Item(lang.T("对比品种…")).ID("compare").Chosen() {
		a.openCompareSearch()
	}
	if !math.IsNaN(price) && m.Item(lang.F("在 %s 添加警报…", a.commaPrice(a.symbol, price))).ID("alert").Chosen() {
		a.openAlerts(price)
	}
	if a.shownCells() > 1 {
		label := "最大化这个图表"
		if a.maxed >= 0 {
			label = "还原布局"
		}
		if m.Item(lang.T(label)).ID("maximize").Chosen() {
			a.maximize(slices.Index(a.cells, a.cell))
		}
	}
	m.Separator()
	if m.Item(lang.T("自动缩放价格")).ID("autoscale").Checked(!a.scale.manual).Chosen() {
		if a.scale.manual {
			a.scale = prices{}
		} else {
			a.manualScale()
		}
	}
	for _, o := range scaleModes {
		if m.Item(lang.F("%s坐标", lang.T(o.label))).ID("scale-" + o.key).Checked(st.Scale == o.key).Chosen() {
			st.Scale = o.key
			a.clearCompareAutoPct()
			a.save()
		}
	}
	m.Separator()
	if m.Item(lang.T("撤销画线")).ID("undo").Shortcut(ui.Cmd, ui.KeyZ).Disabled(len(a.undo) == 0).Chosen() {
		a.undoDrawings()
	}
	if m.Item(lang.T("重做画线")).ID("redo").Shortcut(redoMods, redoKey).Disabled(len(a.redo) == 0).Chosen() {
		a.redoDrawings()
	}
	if m.Item(lang.T("隐藏画线")).ID("hide").Checked(a.set.HideDrawings).Chosen() {
		a.set.HideDrawings, a.sel, a.creating = !a.set.HideDrawings, 0, nil
		a.save()
	}
	if n := len(a.set.Drawings[a.symbol]); n > 0 && m.Item(lang.F("删除全部画线（%d）", n)).ID("clear").Chosen() {
		a.clearDrawings()
	}
	if m.Item(lang.T("对象树…")).ID("tree").Chosen() {
		a.openTree()
	}
	if m.Item(lang.T("导出 CSV 数据…")).ID("export-csv").Chosen() {
		a.post(a.exportCSV)
	}
	m.Separator()
	if m.Item(lang.T("设置…")).ID("settings").Chosen() {
		a.openSettings()
	}
}

// resetView goes back to the newest bar at the default zoom, the prices
// fitted, the panes' too.
func (a *application) resetView() {
	a.view, a.scale = view{spacing: defaultView().spacing, offset: a.home()}, prices{}
	for _, pv := range a.paneViews {
		pv.scale = prices{}
	}
	a.syncTime()
}

// chartInput pans on a drag and zooms on the wheel, around the pointer, a
// mouse wheel's notches easing in (glide); a sideways swipe pans. Over the
// price axis the wheel, and a drag up or down, scale the prices, which then
// stay put, the chart dragging them up and down too, until a double click:
// on the axis that only fits them to the bars again, on the chart it goes
// back to the newest bar as well. On a chart of days a double click in a
// day's column opens its minutes, and so does a click when the settings say
// so. An indicator's pane is the same (paneInput), its prices scaled on
// their own; the time is the same for all panes.
func (a *application) chartInput(ev ui.InputEvent) bool {
	bars, _ := a.displayBars()
	n := len(bars)
	if n == 0 || a.plotW <= 0 {
		return false
	}
	inMain := ev.Y < a.plotH
	onAxis := ev.X > a.plotW
	corner := onAxis && ev.Y >= a.boxH-timeH // under the price axes, the auto switch's
	paneAxis := onAxis && !inMain && !corner
	// Picking the bar to replay from: a click anywhere over the bars.
	if a.replay.picking && ev.Kind == ui.InputPointerDown && ev.Button == 0 && !onAxis && ev.Y < a.boxH-timeH {
		a.cutAt(a.rawBarIndex(a.hoverBar(ev.X, ev.Y, true)))
		return true
	}
	if a.paneInput(ev) || a.drawInput(ev, !onAxis && inMain) {
		return true
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 || corner || paneAxis {
			return false
		}
		a.glide = glide{} // the chart taken in hand stops
		if ev.Clicks >= 2 {
			switch {
			case onAxis:
				a.scale = prices{}
			case !a.openIntraday(ev.X, ev.Y, time.Time{}):
				a.resetView()
			}
			return true
		}
		if onAxis && !a.manualScale() {
			return false
		}
		a.drag, a.dragX, a.dragY, a.dragPane = dragChart, ev.X, ev.Y, 0
		a.pressX, a.pressY = ev.X, ev.Y
		if pn, ok := a.paneAt(ev.Y); ok {
			a.dragPane = a.indicators[pn.idx].ID
		}
		if onAxis {
			a.drag = dragAxis
		}
	case ui.InputPointerMove:
		if a.drag == dragNone {
			return false
		}
		if ev.Button != 0 { // let go somewhere we did not hear of
			a.drag = dragNone
			return true
		}
		dx, dy := ev.X-a.dragX, ev.Y-a.dragY
		a.dragX, a.dragY = ev.X, ev.Y
		if a.drag == dragAxis {
			m := a.axis
			a.scale.zoom(math.Exp(float64(dy)/axisDrag), a.scale.at(m.h*(m.top+m.bottom)/2, m), m)
			return true
		}
		a.view.pan(dx)
		switch pv := a.paneViews[a.dragPane]; {
		case a.dragPane == 0 && a.scale.manual:
			a.scale.pan(dy, a.axis)
		case pv != nil && pv.scale.manual:
			pv.scale.pan(dy, pv.ax)
		}
	case ui.InputPointerUp:
		if a.drag == dragNone {
			return false
		}
		clicked := a.drag == dragChart && !ev.Canceled && a.tool == "" && a.creating == nil &&
			math.Hypot(float64(ev.X-a.pressX), float64(ev.Y-a.pressY)) <= 3
		a.drag = dragNone
		if clicked && a.set.Chart.ClickIntraday {
			// The second click of a double click lands on the dialog's
			// backdrop: for a moment, that closes nothing.
			a.openIntraday(ev.X, ev.Y, ev.Time.Add(500*time.Millisecond))
		}
	case ui.InputScroll:
		if corner || paneAxis {
			return false
		}
		if onAxis {
			if !a.manualScale() {
				return false
			}
			a.scale.zoom(math.Pow(zoomPerNotch, float64(ev.DY/notch)), a.scale.at(ev.Y, a.axis), a.axis)
			return true
		}
		sideways := math.Abs(float64(ev.DX)) > math.Abs(float64(ev.DY))
		f := math.Pow(zoomPerNotch, float64(-ev.DY/notch))
		switch {
		case !ev.Precise && sideways: // a mouse wheel's notches ease in; a touchpad follows the fingers
			a.wheel(1, ev.X, -ev.DX, ev.Time)
			return true
		case !ev.Precise:
			a.wheel(f, ev.X, 0, ev.Time)
			return true
		case sideways:
			a.view.pan(-ev.DX)
		default:
			a.view.zoom(float32(f), ev.X, a.plotW, n, a.widest())
		}
	default:
		return false
	}
	a.clampView(&a.view, a.plotW, n)
	return true
}

// wheel eases in a mouse wheel's notch: a zoom by f around x, or a pan of
// dx, added to what the glide has still to do unless the view moved since.
func (a *application) wheel(f float64, x, dx float32, at time.Time) {
	g := &a.glide
	if !g.moving() || a.view != g.last {
		*g = glide{at: at}
	}
	g.zoom, g.x, g.pan, g.last = g.zoom+math.Log(f), x, g.pan+dx, a.view
}

// glideStep moves the chart its glide's step at now, the charts synced to
// it too, and reports whether there is more to come. Asked for less
// motion, the step is all of it.
func (a *application) glideStep(now time.Time, still bool) bool {
	g := &a.glide
	if !g.moving() {
		return false
	}
	bars, _ := a.displayBars()
	n := len(bars)
	if a.view != g.last || n == 0 || a.plotW <= 0 {
		*g = glide{}
		return false
	}
	k := 1 - math.Exp(-float64(max(now.Sub(g.at), 0))/float64(glideTau))
	done := still || math.Abs(g.zoom*(1-k)) < 1e-3 && math.Abs(float64(g.pan)*(1-k)) < 0.25
	if done {
		k = 1
	}
	dz, dp := g.zoom*k, g.pan*float32(k)
	g.zoom, g.pan, g.at = g.zoom-dz, g.pan-dp, now
	if dz != 0 {
		a.view.zoom(float32(math.Exp(dz)), g.x, a.plotW, n, a.widest())
	}
	a.view.pan(dp)
	a.clampView(&a.view, a.plotW, n)
	a.syncTime()
	if done {
		*g = glide{}
		return false
	}
	g.last = a.view
	return true
}

// watchlist is the column on the right: the search, and the watched markets
// or what the search finds.
func (a *application) watchlist(c *ui.Context, t *ui.Theme, k palette) {
	if a.set.Chart.WatchFolded {
		a.watchFoldStrip(c, t, k)
		return
	}
	w := a.watchWidth()
	ui.Column(c.Key("watch-column")).Width(w).FillHeight().Shrink(0).BorderWidth(0, 0, 0, 1).BorderColor(k.line).Children(func() {
		ui.Box(c).FillWidth().Shrink(0).Padding(12, 12, 4, 12).Children(func() { a.columnSearch(c, t, k) })
		a.watchBar(c, t, k)
		if a.searchQuery() != "" && !a.symSearch {
			a.results(c, t, k)
		} else {
			nums := a.watchCols(w)
			a.columnsHeader(c, t, k, "自选", nums, true)
			a.watchlistRows(c, t, k, 1, nums)
			a.watchDetail(c, t, k)
		}
		a.watchSplitter(c, k, w)
	})
}

// watchFoldStrip is the column folded away: a strip on its edge to open it
// again, the charts taking the room.
func (a *application) watchFoldStrip(c *ui.Context, t *ui.Theme, k palette) {
	ui.Column(c.Key("watch-folded")).Width(watchFoldW).FillHeight().Shrink(0).BorderWidth(0, 0, 0, 1).BorderColor(k.line).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() { a.watchFoldButton(c, t, k, true, false) })
}

// watchFoldButton folds the watchlist away, or opens it: a chevron in the
// middle of its edge, pointing at the edge it folds into, or back at the
// charts, and down for the band, or up.
func (a *application) watchFoldButton(c *ui.Context, t *ui.Theme, k palette, folded, band bool) {
	label, angle := "折叠自选列表", float32(0) // the chevron points right, the way the column folds
	if folded {
		label, angle = "打开自选列表", 180
	}
	if band { // the band folds down, and opens up
		label, angle = "折叠自选列表", 90
		if folded {
			label, angle = "打开自选列表", -90
		}
	}
	w, h := float32(watchFoldW), float32(40)
	if band {
		w, h = 40, watchFoldW
	}
	b := ui.ButtonBase(c.Key("watch-fold")).Size(w, h).Center().Radius(4).Cursor(ui.CursorPointer).Label(lang.T(label))
	if b.Hovered() {
		b.Background(k.hover)
	}
	b.Children(func() { ui.Icon(c, chevronIcon).Size(10, 10).TextColor(t.TextMuted).Rotate(angle) })
	if b.Clicked() {
		a.set.Chart.WatchFolded = !folded
		a.save()
		c.Invalidate()
	}
}

// watchWidth is the watchlist's column as wide as the settings have it, but
// narrower where the window would leave the charts less than chartMinW.
func (a *application) watchWidth() float32 {
	return min(max(float32(cmp.Or(a.set.Chart.WatchW, watchW)), watchMinW), a.watchMaxWidth())
}

func (a *application) watchMaxWidth() float32 {
	if a.winW <= 0 { // not built yet
		return watchMaxW
	}
	room := a.winW - chartMinW
	if a.set.OrderBook {
		room -= orderBookWidth
	}
	if a.set.GEX {
		room -= gexWidth
	}
	return min(watchMaxW, max(room, watchMinW))
}

// watchSplitter is the column's left edge, dragged to make it wider or
// narrower, as TradingView's. The fold button sits in the middle of it.
func (a *application) watchSplitter(c *ui.Context, k palette, w float32) {
	grip := ui.Box(c.Key("watch-splitter")).Absolute().Left(0).Top(0).Bottom(0).Width(5).Cursor(ui.CursorResizeColumn).
		Label(lang.T("拖动调整自选列表的宽度"))
	if grip.Hovered() || grip.Dragging() {
		grip.Children(func() { ui.Box(c).Width(3).FillHeight().Background(k.accent.Alpha(0.6)) })
	}
	if dx, _, ok := grip.Dragged(); ok && dx != 0 {
		a.set.Chart.WatchW = float64(min(max(w-dx, watchMinW), a.watchMaxWidth()))
		c.Invalidate()
	}
	if _, _, ended := grip.DragEnded(); ended {
		a.save()
	}
}

// watchEdgeButton is the fold button in the middle of the column's edge, over
// the splitter that drags it: built after the column so that it takes the
// clicks.
func (a *application) watchEdgeButton(c *ui.Context, t *ui.Theme, k palette) {
	ui.Column(c).Absolute().Right(a.watchWidth() - watchFoldW/2).Top(0).Bottom(0).Width(watchFoldW).Justify(ui.Center).PassThrough().
		Children(func() { a.watchFoldButton(c, t, k, false, false) })
}

// watchBandView is the watchlist in a band under the charts, as wide as
// they are, its top edge dragged to make it higher or lower: the search
// over it, the watched markets in as many columns as fit, and what the
// search finds in a column of its own on the left while it finds.
func (a *application) watchBandView(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	_, wh := c.Size()
	if st.WatchFolded {
		ui.Row(c.Key("watch-folded")).FillWidth().Height(watchFoldW).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(k.line).
			Justify(ui.Center).Children(func() { a.watchFoldButton(c, t, k, true, true) })
		return
	}
	top := max(wh-topChrome-chartMinH, watchMinH)
	h := min(float32(st.WatchH), top)
	band := ui.Column(c.Key("watch-band")).FillWidth().Height(h).Shrink(0)
	a.watchBand = band.Bounds()
	cols := max(int(a.watchBand.W/watchCellW), 1)
	band.Children(func() {
		grip := ui.Box(c.Key("watch-grip")).FillWidth().Height(5).Shrink(0).Cursor(ui.CursorResizeRow).
			Label(lang.T("拖动调整自选列表的高度"))
		edge, thick := k.line, float32(1)
		if grip.Hovered() || grip.Dragging() {
			edge, thick = k.accent.Alpha(0.6), 3
		}
		grip.Children(func() { ui.Box(c).FillWidth().Height(thick).Background(edge) })
		if _, dy, ok := grip.Dragged(); ok && dy != 0 {
			st.WatchH = float64(min(max(h-dy, watchMinH), top))
			c.Invalidate()
		}
		if _, _, ended := grip.DragEnded(); ended {
			a.save()
		}
		// The fold button in the middle of the band's top edge, half over the
		// charts.
		ui.Row(c).Absolute().Left(0).Right(0).Top(-watchFoldW / 2).Height(watchFoldW).Justify(ui.Center).PassThrough().
			Children(func() { a.watchFoldButton(c, t, k, false, true) })
		sw := a.watchWidth()
		ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(sw).Shrink(0).Padding(2, 12, 8, 12).Children(func() { a.columnSearch(c, t, k) })
			ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.watchBar(c, t, k) })
		})
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			left := a.watchBand.W
			if a.searchQuery() != "" && !a.symSearch {
				ui.Column(c).Width(sw).FillHeight().Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(k.line).Children(func() {
					a.results(c, t, k)
				})
				left -= sw
				cols = max(int(left/watchCellW), 1)
			}
			cellW := (left - 8 - 16*float32(cols-1)) / float32(cols) // the grid's padding and gaps
			ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() { a.watchlistRows(c, t, k, cols, a.watchCols(cellW)) })
		})
	})
}

// The places the watchlist can go, each with its icon.
var (
	watchRightIcon  = svg("<rect x='1.5' y='2.5' width='13' height='11' rx='1.5'/><path d='M10 2.5v11'/>")
	watchBottomIcon = svg("<rect x='1.5' y='2.5' width='13' height='11' rx='1.5'/><path d='M1.5 9.5h13'/>")
	watchHiddenIcon = svg("<rect x='1.5' y='2.5' width='13' height='11' rx='1.5'/>")
	watchIcons      = map[string]*ui.SVG{"": watchRightIcon, "bottom": watchBottomIcon, "hidden": watchHiddenIcon}
)

// watchButton, in the title bar, opens a menu of where the watchlist goes:
// on the right, under the charts or nowhere, which it brings back from.
func (a *application) watchButton(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	b := ui.ButtonBase(c.Key("watch-place")).Size(32, 32).Shrink(0).Margin(0, 4, 0, 0).Center().Radius(6).Cursor(ui.CursorPointer).
		Label(lang.T("自选列表的位置")).Tooltip(lang.T("自选列表：放在右边、下方，或者隐藏"))
	switch {
	case a.watchMenu:
		b.Background(k.chosen)
	case b.Hovered():
		b.Background(k.hover)
	}
	b.Children(func() { ui.Icon(c, watchIcons[st.Watchlist]).Size(19, 19).TextColor(t.TextMuted) })
	if b.Clicked() {
		a.watchMenu = !a.watchMenu
	}
	ui.Popover(c, b, &a.watchMenu, func() {
		ui.Column(c).Width(200).Padding(4).Gap(2).Children(func() {
			for _, o := range watchPlaces {
				chosen := st.Watchlist == o.key
				item := ui.Row(c.Key("watch-place-"+o.key)).FillWidth().Height(32).Padding(0, 10).Gap(10).AlignItems(ui.Center).Radius(4).
					Cursor(ui.CursorPointer).Label(lang.F("自选列表：%s", lang.T(o.label)))
				col := t.Text
				switch {
				case chosen:
					item.Background(k.chosen)
					col = k.accent
				case item.Hovered():
					item.Background(k.hover)
				}
				item.Children(func() {
					ui.Icon(c, watchIcons[o.key]).Size(16, 16).TextColor(col)
					ui.Text(c, lang.T(o.label)).FontSize(13).TextColor(col).SingleLine()
				})
				if item.Clicked() {
					a.watchMenu = false
					st.Watchlist = o.key
					st.WatchFolded = false
					a.save()
				}
			}
		})
	})
}

// columnsHeader names the columns of quoteRow's: the market, then nums.
// Sortable, it is the watchlist's: a click on a name sorts its sections by
// it, high to low, then low to high, then as dragged, as TradingView's do;
// the edges between drag the columns wider, and its menu, at its right end
// or a right click, picks the columns shown.
func (a *application) columnsHeader(c *ui.Context, t *ui.Theme, k palette, title string, nums []shownCol, sortable bool) {
	padRight, gap := float32(12), float32(6)
	if sortable {
		padRight, gap = watchRemovePad, 0 // colGrip in each gap
	}
	head := ui.Row(c.Key("columns-"+title)).FillWidth().Height(28).Shrink(0).Padding(0, padRight, 0, 12).Gap(gap).AlignItems(ui.Center)
	if sortable {
		head.ContextMenu(a.watchColsMenu)
	}
	head.Children(func() {
		col := func(key, label string, w float32) {
			label = lang.T(label)
			b := ui.Row(c.Key("sort-" + key)).FillHeight().Gap(3).AlignItems(ui.Center)
			if w > 0 {
				b.Width(w).Shrink(0).Justify(ui.End)
			} else {
				b.Grow(1).MinWidth(0)
			}
			on := sortable && a.set.WatchSort.Col == key
			fg := t.TextMuted
			if sortable {
				b.Cursor(ui.CursorPointer).Label(lang.F("按%s排序", label))
				if on || b.Hovered() {
					fg = t.Text
				}
			}
			b.Children(func() {
				chevron := func() {
					if on {
						ui.Icon(c, chevronIcon).Size(9, 9).Shrink(0).TextColor(fg).Rotate(map[bool]float32{true: 90, false: -90}[a.set.WatchSort.Desc])
					}
				}
				if w > 0 { // the numbers right-aligned under their names
					chevron()
				}
				ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine().MinWidth(0)
				if w == 0 {
					chevron()
				}
			})
			if sortable && b.Clicked() {
				a.set.WatchSort = a.set.WatchSort.next(key)
				a.save()
			}
		}
		col("sym", title, 0)
		for _, n := range nums {
			if sortable {
				a.colGrip(c, k, n)
			}
			col(n.key, n.label, n.w)
		}
		if !sortable && a.symSearch { // over the rows' button that watches
			ui.Box(c).Width(26).Shrink(0)
		}
		if sortable {
			b := ui.ButtonBase(c.Key("watch-columns")).Absolute().Right(2).Top(5).Size(18, 18).Center().Radius(4).Cursor(ui.CursorPointer).
				Label(lang.T("自选列表的列")).Tooltip(lang.T("选择显示的列"))
			ink := t.TextMuted
			if b.Hovered() {
				b.Background(k.hover)
				ink = t.Text
			}
			b.Children(func() { ui.Icon(c, columnsIcon).Size(13, 13).TextColor(ink) }).Menu(a.watchColsMenu)
		}
	})
}

// columnSearch is the watchlist's search box; while the symbol search is
// open over the charts, which edits the same query, it waits, empty.
func (a *application) columnSearch(c *ui.Context, t *ui.Theme, k palette) {
	if !a.symSearch {
		if a.searchQuery() == "" {
			a.searchIdx, a.searchReveal = 0, false
			a.searchShown = searchFilter{}
			a.visibleSearchHits = a.visibleSearchHits[:0]
		}
		a.searchBox(c, t, k)
		return
	}
	ui.Row(c.Key("search-idle")).FillWidth().Height(32).Padding(0, 4, 0, 10).Gap(6).AlignItems(ui.Center).Radius(6).Background(k.field).Children(func() {
		ui.Icon(c, searchIcon).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
	})
}

// searchBox is the search: its icon, the field, which it returns, and a
// button clearing it.
func (a *application) searchBox(c *ui.Context, t *ui.Theme, k palette) (field ui.Element) {
	ui.Row(c.Key("search")).FillWidth().Height(32).Padding(0, 4, 0, 10).Gap(6).AlignItems(ui.Center).Radius(6).Background(k.field).Children(func() {
		ui.Icon(c, searchIcon).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
		field = a.searchField(c, t, k)
		if a.query == "" && a.qb.compose == "" {
			return
		}
		x := ui.ButtonBase(c.Key("clear")).Size(24, 24).Shrink(0).Center().Radius(4).Label(lang.T("清空搜索")).Cursor(ui.CursorPointer)
		if x.Hovered() {
			x.Background(k.hover)
		}
		if x.Children(func() { ui.Icon(c, clearIcon).Size(12, 12).TextColor(t.TextMuted) }).Clicked() {
			a.clearSearch()
		}
	})
	return field
}

// results lists what the search finds; picking one shows it and watches it,
// or, in the symbol search, shows it only, a button on its row watching it.
// The search shows the first few of each section, the section with the best
// match first; a section's 全部 shows all of it, up to searchWhole.
const (
	searchPeek  = 4
	searchWhole = 100
)

func (a *application) results(c *ui.Context, t *ui.Theme, k palette) {
	note := func(s string) { ui.Text(c, s).FontSize(12).TextColor(t.TextMuted).Padding(4, 12) }
	q := a.searchQuery()
	a.loadUS() // asked again a while after it did not come
	a.searchUS(q)
	a.searchZh(q)
	if a.allState == 3 {
		ui.Row(c).Padding(4, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, lang.T("币安的交易对列表没加载上")).FontSize(12).TextColor(t.TextMuted)
			if ui.Button(c, lang.T("重试")).Clicked() {
				a.loadAll()
			}
		})
	}
	f := a.filter(q)
	groups := a.searchGroups(f)
	if !a.symSearch && f.kind != "" && len(groups) == 0 {
		a.searchKind, f.kind = "", ""
		groups = a.searchGroups(f)
	}
	if f != a.searchShown {
		a.searchShown, a.searchIdx, a.searchReveal = f, 0, true
	}
	n := searchPeek
	if f.kind != "" || f.exchange != "" {
		n = searchWhole
	}
	shown := a.visibleSearchHits[:0]
	for _, g := range groups {
		shown = append(shown, g.hits[:min(n, len(g.hits))]...)
	}
	a.visibleSearchHits = shown
	a.searchIdx = min(a.searchIdx, max(0, len(shown)-1))
	if len(shown) == 0 {
		switch {
		case q == "":
			note(lang.T("没有可浏览的品种"))
		case a.allState < 2 || a.perpState < 2 && a.perpState != 0 || a.usAsking == q || a.zhAsking == q:
			note(lang.F("正在搜索「%s」…", q))
		default:
			note(lang.F("没有找到「%s」", q))
		}
		a.perpNote(c, t)
		return
	}
	a.priceHits(q, shown)
	// OANDA's prices carry no opening price, so its move comes from its bars.
	var oanda []string
	for _, h := range shown {
		if market.IsOanda(h.Symbol) {
			oanda = append(oanda, h.Symbol)
		}
	}
	a.askDayOpens(oanda)
	kind := rowFound
	if a.symSearch {
		kind = rowPicker
	}
	nums := searchCols(a.watchWidth() >= amountMinW || a.symSearch)
	a.columnsHeader(c, t, k, "搜索结果", nums, false)
	var picked, expand, toggled string
	back := false
	ui.Scroll(c.Key("results")).Grow(1).FillWidth().MinHeight(0).Children(func() {
		for _, g := range groups {
			whole := !a.symSearch && f.kind != ""
			if a.hitGroupHeading(c, t, k, g, whole, !a.symSearch && len(g.hits) > n) {
				if whole {
					back = true
				} else {
					expand = g.sec.key
				}
			}
			count := min(n, len(g.hits))
			for _, h := range shown[:count] {
				qt, hasQ := a.quotes[h.Symbol]
				if h.Last > 0 {
					qt, hasQ = h, true
				}
				switch open, act := a.quoteRow(c, t, k, h.Symbol, qt, hasQ, kind, nums); {
				case act:
					toggled = h.Symbol
				case open:
					picked = h.Symbol
				}
			}
			shown = shown[count:]
			if n == searchWhole && len(g.hits) > n {
				note(lang.F("还有 %d 个，打得再具体些", len(g.hits)-n))
			}
		}
		a.perpNote(c, t)
		if q != "" && a.usAsking == q {
			note(lang.T("正在问 Yahoo 美股…"))
		}
		if q != "" && a.zhAsking == q {
			note(lang.T("正在问东方财富…"))
		}
	})
	switch {
	case toggled != "" && a.watched(toggled):
		a.unwatch(toggled)
	case toggled != "":
		a.watch(toggled)
	case picked != "" && a.symSearch:
		a.choose(picked)
	case picked != "":
		a.pick(picked)
	case expand != "":
		a.searchKind = expand
	case back:
		a.searchKind = ""
	}
}

// perpNote says the perpetuals did not come, which is a proxy missing from
// mainland China, with a button to ask again.
func (a *application) perpNote(c *ui.Context, t *ui.Theme) {
	if a.perpState != 3 {
		return
	}
	ui.Row(c).Padding(4, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, lang.T("币安永续没连上（国内要开代理）")).FontSize(12).TextColor(t.TextMuted)
		if ui.Button(c, lang.T("重试")).Clicked() {
			a.loadPerps()
		}
	})
}

// hitGroupHeading heads a section of the search's: its name and how many
// it found, with 全部 to show it whole when it has more than shows, and when
// it shows whole, 全部结果 to go back. It reports a click on either.
func (a *application) hitGroupHeading(c *ui.Context, t *ui.Theme, k palette, g hitGroup, whole, more bool) (clicked bool) {
	ui.Row(c.Key("hits-"+g.sec.key)).FillWidth().Height(30).Shrink(0).Padding(0, 10, 0, 12).Gap(6).AlignItems(ui.Center).Children(func() {
		link := func(key, label, text string) {
			b := ui.ButtonBase(c.Key(key)).Height(24).PaddingX(6).Center().Radius(4).Cursor(ui.CursorPointer).Label(lang.T(label))
			if b.Hovered() {
				b.Background(k.hover)
			}
			b.Children(func() { ui.Text(c, lang.T(text)).FontSize(12).TextColor(k.accent).SingleLine() })
			clicked = b.Clicked()
		}
		if whole {
			link("hits-back", "返回全部结果", "‹ 全部结果")
			ui.Box(c).Grow(1)
		}
		ui.Text(c, lang.T(g.sec.label)).FontSize(12).FontWeight(600).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, strconv.Itoa(len(g.hits))).FontSize(11).FontFeatures("tnum").TextColor(k.muted).SingleLine()
		if !whole {
			ui.Box(c).Grow(1)
			if more {
				link("hits-all-"+g.sec.key, lang.F("查看全部%s", lang.T(g.sec.label)), "全部 ›")
			}
		}
	})
	return clicked
}

// What a quoteRow is: a market the watchlist's search found, which a click
// watches; one on the watchlist, which wears a flag and comes off; or one
// the symbol search found, whose button watches it or takes it off.
type rowKind int

const (
	rowFound rowKind = iota
	rowWatched
	rowPicker
)

var checkIcon = svg("<path d='m3.5 8.5 3 3 6-7'/>")

// quoteRow is one market: name, last price and move over 24 hours; on the
// watchlist, the row has a flag and a remove button. In the symbol search,
// it has a watch toggle. act reports a click on either watchlist button.
// Listed names and crypto exchanges sit below the symbol.
func (a *application) quoteRow(c *ui.Context, t *ui.Theme, k palette, sym string, q market.Ticker, hasQ bool, kind rowKind, nums []shownCol) (open, act bool) {
	base, _ := a.names(sym)
	tag, label := exchangeTag(sym), base+a.after(sym)
	if tag != "" {
		label += "  " + tag
	}
	head, sub := a.after(sym), tag
	if market.IsListed(sym) {
		head, sub = "", strings.TrimSpace(a.after(sym))
	}
	in, _ := market.InstrumentOf(sym)
	row := ui.Row(c.Key("row-"+sym)).FillWidth().Height(38).Shrink(0).Padding(0, 12).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
	hovered := row.Hovered()
	selected := kind != rowWatched && len(a.visibleSearchHits) > a.searchIdx && a.visibleSearchHits[a.searchIdx].Symbol == sym
	switch {
	case selected:
		row.Background(k.accent.Alpha(0.25)).AccessSelected(true)
		if a.searchReveal {
			row.ScrollIntoView()
			a.searchReveal = false
		}
	case sym == a.symbol || kind == rowPicker && a.symSearchCompare && a.hasCompare(sym):
		row.Background(k.chosen)
	case hovered:
		row.Background(k.hover)
	}
	if kind == rowWatched {
		row.Padding(0, watchRemovePad, 0, 12).ContextMenu(func(m *ui.Menu) { a.rowMenu(m, sym) })
		if sym == a.reveal { // stepped to by the keys
			row.ScrollIntoView()
			a.reveal = ""
		}
	}
	flagged := false
	row.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			a.symIcon(c, sym, 22)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).FillWidth().Gap(2).AlignItems(ui.Start).Children(func() {
					ui.RichText(c, ui.Span{Text: base, Size: 14, Weight: 600, Color: k.text}, ui.Span{Text: head, Size: 12, Color: t.TextMuted}).
						Shrink(1).MinWidth(0).SingleLine()
					if in.Delay > 0 { // TradingView's D, high beside the name
						ui.Text(c, "D").FontSize(9).FontWeight(700).TextColor(k.amber).Shrink(0).SingleLine()
					}
				})
				if sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted).SingleLine().MinWidth(0)
				}
			})
		})
		price, move, pct, vol, col := "—", "", "", "", t.TextMuted
		if hasQ && q.QuoteVolume > 0 {
			vol = formatVolume(q.QuoteVolume)
		}
		if hasQ {
			price = a.commaPrice(sym, q.Last)
			// The watchlist's moves count from when the day began, the search's
			// over 24 hours. OANDA's prices carry no open, so it counts from
			// the day's too, as it does on the watchlist.
			chg, ok := q.Change(), true
			if kind == rowWatched || market.IsOanda(sym) {
				chg, ok = a.change(sym, q)
			}
			if ok {
				move, pct, col = a.signedPrice(sym, q.Last-q.Last/(1+chg)), fmt.Sprintf("%+.2f%%", chg*100), k.move(chg)
			}
		}
		for _, n := range nums {
			cell := func(s string, size float32, ink ui.Color) ui.Element {
				return ui.Text(c, s).FontSize(size).FontFeatures("tnum").TextColor(ink).Width(n.w).Shrink(0).TextAlign(ui.End).SingleLine()
			}
			switch n.key {
			case "last":
				cell(price, 14, k.text).FontWeight(500)
			case "chg":
				cell(move, 13, col)
			case "pct":
				cell(pct, 13, col)
			case "vol":
				cell(vol, 13, t.TextMuted)
			}
		}
		switch {
		case kind == rowPicker:
			act = a.watchToggle(c, t, k, sym)
		case kind == rowWatched:
			flagged = a.flagRibbon(c, k, sym, hovered)
			if hovered {
				remove := ui.ButtonBase(c.Key("watch-del-"+sym)).Absolute().Right(2).Top(9).Size(18, 20).Center().Radius(4).
					Cursor(ui.CursorPointer).Label(lang.F("移出自选 %s", base)).Tooltip(lang.T("移出自选"))
				ink := t.TextMuted
				if remove.Hovered() {
					remove.Background(k.chosen)
					ink = t.Text
				}
				act = remove.Children(func() { ui.Icon(c, clearIcon).Size(12, 12).TextColor(ink) }).Clicked()
			}
		}
	})
	return row.Clicked() && !act && !flagged, act
}

// flagRibbon is a watchlist row's flag, on its left edge as TradingView's:
// in its color while the market wears one, a click taking it off; faint
// while the pointer is on a row without, a click putting the red one on. It
// reports a click.
func (a *application) flagRibbon(c *ui.Context, k palette, sym string, hovered bool) bool {
	f, flagged := flagColorOf(a.set.Flags[sym])
	if !flagged && !hovered {
		return false
	}
	label, col, key := lang.T("加红旗"), k.muted.Alpha(0.5), flagColors[0].key
	if flagged {
		label, col, key = lang.F("清除%s", lang.T(f.label)), f.color, ""
	}
	b := ui.ButtonBase(c.Key("flag-"+sym)).Absolute().Left(0).Top(9).Size(14, 20).Center().Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	if !flagged && b.Hovered() {
		col = flagColors[0].color.Alpha(0.75)
	}
	b.Children(func() { ui.Icon(c, flagIcon).Size(10, 14).TextColor(col) })
	if !b.Clicked() {
		return false
	}
	a.later = append(a.later, func() { a.setFlag(sym, key) })
	return true
}

// watchToggle is the symbol search's button that watches a market, or
// takes it off the watchlist, a tick showing it is on. It reports a click.
func (a *application) watchToggle(c *ui.Context, t *ui.Theme, k palette, sym string) bool {
	label, icon, col := lang.T("加入自选"), plusIcon, t.TextMuted
	if a.watched(sym) {
		label, icon, col = lang.T("已在自选，点一下移出"), checkIcon, k.accent
	}
	b := ui.ButtonBase(c.Key("watch-toggle-"+sym)).Size(26, 26).Shrink(0).Center().Radius(13).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(k.hover)
	}
	return b.Children(func() { ui.Icon(c, icon).Size(13, 13).TextColor(col) }).Clicked()
}

// priceText is a price in a list: at the market's step once known, else as
// short as it goes.
func (a *application) priceText(sym string, p float64) string {
	if tick := a.tick(sym); tick > 0 {
		return formatPrice(p, decimals(tick))
	}
	return strconv.FormatFloat(p, 'f', -1, 64)
}

// commaPrice is priceText with its thousands apart, as the watchlist, the
// top bar and the market's detail read: 80,076.68.
func (a *application) commaPrice(sym string, p float64) string { return commas(a.priceText(sym, p)) }

// signedPrice is a move in price, signed: +7.22, -214.50.
func (a *application) signedPrice(sym string, d float64) string {
	if d < 0 {
		return "-" + a.commaPrice(sym, -d)
	}
	return "+" + a.commaPrice(sym, d)
}

// commas puts a comma between each three digits of a number's whole part.
func commas(s string) string {
	sign := ""
	if s != "" && (s[0] == '-' || s[0] == '+') {
		sign, s = s[:1], s[1:]
	}
	whole, frac, dot := strings.Cut(s, ".")
	if len(whole) <= 3 || strings.ContainsAny(whole, "eE") {
		return sign + s
	}
	var b strings.Builder
	b.WriteString(sign)
	for i := range len(whole) {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(whole[i])
	}
	if dot {
		b.WriteString("." + frac)
	}
	return b.String()
}

// sortBy is how the watchlist's sections are sorted: by col ("sym", "last",
// "chg", "pct"), high to low when desc; "" as dragged.
type sortBy struct {
	Col  string `json:",omitempty"`
	Desc bool   `json:",omitempty"`
}

// next is the sort after a click on col's name: high to low, low to high,
// then as dragged.
func (s sortBy) next(col string) sortBy {
	switch {
	case s.Col != col:
		return sortBy{col, true}
	case s.Desc:
		return sortBy{col, false}
	}
	return sortBy{}
}
