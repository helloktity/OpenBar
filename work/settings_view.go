package main

import (
	"cmp"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

// The settings dialog, after TradingView's: its pages on the left, a page's
// rows on the right. What changes shows on the chart at once; 确认 keeps it,
// 取消, Escape or a click beside the dialog puts it back as it was.

var (
	gearIcon  = svg("<path d='M13.5 5H8M8 11H2.5'/><circle cx='5' cy='5' r='2.2'/><circle cx='11' cy='11' r='2.2'/>")
	lookIcon  = svg("<circle cx='8' cy='8' r='5.5'/><path d='M8 2.5a5.5 5.5 0 0 1 0 11z' fill='currentColor'/>")
	scaleIcon = svg("<path d='M2.5 2v11.5H14'/><path d='m5 10 3-3 2 2 3.5-4.5'/>")
	chartIcon = svg("<rect x='2.5' y='2.5' width='11' height='11' rx='1.5'/><path d='M2.5 8h11M8 2.5v11'/>")
	dataIcon  = svg("<path d='M3 4.5c0-1.2 2.5-2 5-2s5 .8 5 2-2.5 2-5 2-5-.8-5-2z'/><path d='M3 4.5v3c0 1.2 2.5 2 5 2s5-.8 5-2v-3'/><path d='M3 7.5v3c0 1.2 2.5 2 5 2s5-.8 5-2v-3'/>")
	syncIcon  = svg("<path d='M13 6.5A5 5 0 0 0 3.6 5M3 9.5A5 5 0 0 0 12.4 11'/><path d='M3.5 2.5V5H6M12.5 13.5V11H10'/>")
	aboutIcon = svg("<circle cx='8' cy='8' r='6'/><path d='M8 7.3v3.9'/><circle cx='8' cy='5.1' r='.5' fill='currentColor'/>")
	tradeIcon = svg("<path d='M2.5 12.5 6 8.5l2.8 2.2L13.5 4.5'/><path d='M10.5 4.5h3v3'/><path d='M2.5 14.5h11'/>")
)

// settingsPages are the settings' pages; style is a page of the chart's
// style, the one 恢复默认 puts back.
var settingsPages = []struct {
	label string
	icon  *ui.SVG
	build func(a *application, c *ui.Context, t *ui.Theme, k palette)
	style bool
}{
	{"外观", lookIcon, (*application).lookPage, true},
	{"K线", candleIcon, (*application).candlesPage, true},
	{"图表", chartIcon, (*application).chartPage, true},
	{"坐标", scaleIcon, (*application).scalesPage, true},
	{"数据源", dataIcon, (*application).dataPage, false},
	{"本地接口", apiIcon, (*application).apiPage, false},
	{"同步", syncIcon, (*application).syncPage, false},
	{"交易", tradeIcon, (*application).tradePage, false},
	{"关于", aboutIcon, (*application).aboutPage, false},
}

// choice is a control's own copy of a value. MyGo writes a drop-down's or a
// color well's input back after the frame is built, so the control binds
// something that outlives the frame; shown is what the last frame showed,
// and v differing from it is the user's change.
type choice[T comparable] struct{ v, shown T }

// bind is called once a frame with what should show; it returns what to
// bind the control to and, when changed, what the user just picked.
func (ch *choice[T]) bind(current T) (p *T, picked T, changed bool) {
	if ch.v != ch.shown {
		ch.shown = ch.v
		return &ch.v, ch.v, true
	}
	ch.v, ch.shown = current, current
	return &ch.v, current, false
}

func (a *application) openSettings() {
	a.before, a.editing, a.dialog = a.set.Chart, true, true
	a.oandaBefore = a.set.Oanda
	a.beforeTq = [2]string{a.set.TqUser, a.set.TqPass}
	a.beforeAPI, a.beforeAPIPort = a.set.LocalAPI, a.set.LocalAPIPort
	a.apiPortInput = strconv.Itoa(localAPIPort(a.set.LocalAPIPort))
	c := a.set.OrderConfirm
	a.confirmAll, a.confirmBuy, a.confirmSell = !c.SkipAll, !c.SkipBuy, !c.SkipSell
	a.confirmClose, a.confirmStop, a.confirmCancel = !c.SkipClose, !c.SkipStop, !c.SkipCancel
	a.signalHookBefore, a.signalWebhookBefore = a.set.AutoTrade.SignalHook, a.set.AutoTrade.SignalWebhook
	a.langBefore = a.lang.chosen()
}

// openSettingsPage opens the settings on the page labeled label.
func (a *application) openSettingsPage(label string) {
	a.openSettings()
	for i, pg := range settingsPages {
		if pg.label == label {
			a.page = i
			return
		}
	}
}

// closeSettings keeps the settings, or puts back what they were.
func (a *application) closeSettings(keep bool) {
	a.editing, a.dialog = false, false
	if keep {
		if port, ok := validatePortInput(a.apiPortInput); ok {
			if port == defaultLocalAPIPort && a.beforeAPIPort == 0 {
				a.set.LocalAPIPort = 0
			} else {
				a.set.LocalAPIPort = port
			}
		} else {
			a.set.LocalAPIPort = a.beforeAPIPort
			a.apiPortInput = strconv.Itoa(localAPIPort(a.beforeAPIPort))
			a.notify(lang.T("API 端口无效（需为 1024–65535），已保留原端口"), "")
		}
		if a.set.Chart.Scale != a.before.Scale {
			a.clearCompareAutoPct()
		}
		a.set.OrderConfirm = orderConfirmSettings{
			SkipAll: !a.confirmAll, SkipBuy: !a.confirmBuy, SkipSell: !a.confirmSell,
			SkipClose: !a.confirmClose, SkipStop: !a.confirmStop, SkipCancel: !a.confirmCancel,
		}
		a.save()
		if a.set.Oanda != a.oandaBefore {
			a.applyOanda()
		}
		a.syncLocalAPI()
		if [2]string{a.set.TqUser, a.set.TqPass} != a.beforeTq {
			a.tq.SetLogin(a.set.TqUser, a.set.TqPass)
			for _, cl := range a.allCells() { // their charts, failed for the account, load again
				if market.IsCnFuture(cl.symbol) {
					a.on(cl, func() { a.open(cl.symbol, cl.interval) })
				}
			}
		}
	} else {
		if a.set.Chart.Theme != a.before.Theme {
			applyTheme(a.before.Theme)
		}
		a.set.Chart = a.before
		a.set.Oanda = a.oandaBefore
		a.set.TqUser, a.set.TqPass = a.beforeTq[0], a.beforeTq[1]
		a.set.LocalAPI, a.set.LocalAPIPort = a.beforeAPI, a.beforeAPIPort
		a.apiPortInput = strconv.Itoa(localAPIPort(a.set.LocalAPIPort))
		a.set.AutoTrade.SignalHook, a.set.AutoTrade.SignalWebhook = a.signalHookBefore, a.signalWebhookBefore
		if a.lang.chosen() != a.langBefore {
			a.lang.choose(a.langBefore)
		}
	}
}

// language is the language OpenBar shows, as the user chose it: "" follows
// the system's, else "zh-Hans" or "en". The app's is MyGo's, which keeps
// the choice for the next launches; ownLanguage stands in for it in tests.
type language struct {
	chosen func() string
	choose func(tag string)
}

func ownLanguage() language {
	var tag string
	return language{
		chosen: func() string { return tag },
		choose: func(t string) { tag = t; lang.Set(cmp.Or(t, "zh-Hans")) },
	}
}

// languages are those OpenBar speaks, each named in itself.
var languages = []option{{"", "跟随系统"}, {"zh-Hans", "简体中文"}, {"en", "English"}}

// gearButton opens the settings.
func (a *application) gearButton(c *ui.Context, t *ui.Theme, k palette) {
	b := ui.ButtonBase(c.Key("gear")).Size(32, 32).Shrink(0).Center().Radius(6).Cursor(ui.CursorPointer).Label(lang.T("图表设置")).Tooltip(lang.T("图表设置"))
	if b.Hovered() {
		b.Background(k.hover)
	}
	if b.Children(func() { ui.Icon(c, gearIcon).Size(19, 19).TextColor(t.TextMuted) }).Clicked() {
		a.openSettings()
	}
}

func (a *application) settingsDialog(c *ui.Context, t *ui.Theme, k palette) {
	if a.editing && !a.dialog { // closed by Escape or a click beside it
		a.closeSettings(false)
	}
	if !a.dialog {
		return
	}
	_, wh := c.Size()
	dialogBase(c.Key("settings"), &a.dialog, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(720).Height(min(680, wh-48)).Radius(10).Background(k.bg).Border(1, k.line).
			Shadow(0, 12, 40, 0, ui.RGBA(0, 0, 0, 0.35)).Label(lang.T("图表设置"))
		ui.Column(c).FillWidth().FillHeight().Children(func() {
			dialogHeader(c, t, k, "设置", "关闭设置", func() { a.closeSettings(false) })
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Width(168).Shrink(0).FillHeight().Padding(4, 10, 0, 12).Gap(2).Children(func() {
					for i, pg := range settingsPages {
						a.pageButton(c, t, k, i, pg.label, pg.icon)
					}
				})
				pg := settingsPages[a.page]
				ui.Scroll(c.Key("settings-" + pg.label)).Grow(1).FillHeight().MinWidth(0).Children(func() {
					ui.Column(c).FillWidth().Padding(0, 28, 24, 16).Children(func() { pg.build(a, c, t, k) })
				})
			})
			ui.Row(c).FillWidth().Height(64).Shrink(0).Padding(0, 20).Gap(10).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
				if settingsPages[a.page].style && ui.Button(c, lang.T("恢复默认")).Clicked() {
					theme := a.set.Chart.Theme
					a.set.Chart = defaultStyle()
					a.set.Chart.Theme = theme
				}
				ui.Box(c).Grow(1)
				if ui.Button(c, lang.T("取消")).Clicked() {
					a.closeSettings(false)
				}
				if ui.PrimaryButton(c, lang.T("确认")).Clicked() {
					a.closeSettings(true)
				}
			})
		})
	})
}

func (a *application) pageButton(c *ui.Context, t *ui.Theme, k palette, i int, label string, icon *ui.SVG) {
	key, label := label, lang.T(label)
	b := ui.Row(c.Key("page-"+key)).FillWidth().Height(36).Padding(0, 10).Gap(10).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).Label(label)
	col, weight := t.Text, 400
	switch {
	case i == a.page:
		b.Background(k.field)
		weight = 600
	case b.Hovered():
		b.Background(k.hover)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(col)
		ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(col).SingleLine()
	})
	if b.Clicked() {
		a.page = i
	}
}

// The helpers below take what they say in Chinese, as their keys, and say
// it in the language shown.

func section(c *ui.Context, t *ui.Theme, title string) {
	ui.Text(c, lang.T(title)).FontSize(13).FontWeight(600).TextColor(t.Text).Padding(22, 0, 6, 0)
}

// noteW is how wide a page's notes run, the width of its rows.
const noteW = 480

// sectionNote says what a section is for, under its title.
func sectionNote(c *ui.Context, t *ui.Theme, title string) {
	ui.Text(c, lang.T(title)).FontSize(12).TextColor(t.TextMuted).MaxWidth(noteW).Padding(0, 0, 8, 0)
}

// checkW is how far a dependent check box sits under the one that controls it.
const checkW = 24

// row is a setting: its name, and the controls beside it.
func row(c *ui.Context, name string, controls func()) {
	ui.Row(c).FillWidth().MinHeight(40).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, lang.T(name)).FontSize(13).Width(150).Shrink(0)
		ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(controls)
	})
}

// checkRow is a setting switched by a check box, with what else it takes
// beside it; with nothing else its name takes the row.
func checkRow(c *ui.Context, on *bool, name string, controls func()) {
	ui.Row(c).FillWidth().MinHeight(40).Gap(12).AlignItems(ui.Center).Children(func() {
		box := ui.Checkbox(c.Key("check-"+name), on, lang.T(name))
		if controls != nil {
			box.Width(150).Shrink(0)
			ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(controls)
		}
	})
}

// dropdown is a drop-down of opts showing the one keyed cur; set takes what the
// user picks.
func (a *application) dropdown(c *ui.Context, key string, opts []option, cur string, set func(string)) ui.Element {
	ch := a.picks[key]
	if ch == nil {
		ch = &choice[string]{}
		a.picks[key] = ch
	}
	p, picked, changed := ch.bind(lang.T(labelOf(opts, cur)))
	labels := make([]string, len(opts))
	for i, o := range opts {
		labels[i] = lang.T(o.label)
		if changed && labels[i] == picked {
			set(o.key)
		}
	}
	return ui.Select(c.Key(key), p, labels).Width(240).Label(lang.T(key))
}

// well is a color well showing cur; set takes the color the user picks.
func (a *application) well(c *ui.Context, key string, cur ui.Color, set func(hexColor)) ui.Element {
	ch := a.colors[key]
	if ch == nil {
		ch = &choice[ui.Color]{}
		a.colors[key] = ch
	}
	p, picked, changed := ch.bind(cur)
	if changed {
		set(hexColor(picked))
	}
	return ui.ColorWell(c.Key(key), p).Label(lang.T(key))
}

// upDown is a pair of color wells, for rising and for falling bars.
func (a *application) upDown(c *ui.Context, key string, up, down *hexColor, defUp, defDown ui.Color) {
	a.well(c, key+"涨", up.or(defUp), func(h hexColor) { *up = h }).Label(lang.F("%s%s颜色", lang.T(key), lang.T("上涨"))).Tooltip(lang.T("上涨"))
	a.well(c, key+"跌", down.or(defDown), func(h hexColor) { *down = h }).Label(lang.F("%s%s颜色", lang.T(key), lang.T("下跌"))).Tooltip(lang.T("下跌"))
}

// lookPage is what the window looks like and speaks, the things looked for
// first: the theme, the language, the zoom and where the watchlist goes.
func (a *application) lookPage(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	section(c, t, "窗口")
	row(c, "主题", func() {
		a.dropdown(c, "主题", themes, st.Theme, func(v string) {
			st.Theme = v
			applyTheme(v)
		})
	})
	row(c, "语言", func() { a.dropdown(c, "语言", languages, a.lang.chosen(), a.lang.choose) })
	row(c, "界面缩放", func() {
		a.dropdown(c, "界面缩放", zooms, strconv.FormatFloat(a.uiZoom(), 'f', -1, 64), func(v string) { st.Zoom, _ = strconv.ParseFloat(v, 64) }).
			Tooltip(lang.T("整个窗口的文字、图标和图表一起放大缩小；也可以按 ⌘= 和 ⌘-，⌘0 回到实际大小"))
	})
	row(c, "自选列表", func() {
		a.dropdown(c, "自选列表", watchPlaces, st.Watchlist, func(v string) { st.Watchlist = v }).
			Tooltip(lang.T("搜索框和自选列表放在哪里；顶栏右边的按钮也能换，放在下方时拖它的上沿调高度"))
	})
}

// candlesPage is how the bars are drawn: their type, their colors, and what
// else goes with them.
func (a *application) candlesPage(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	section(c, t, "类型")
	row(c, "图表类型", func() { a.dropdown(c, "图表类型", chartTypes, st.Type, func(v string) { st.Type = v }) })
	if st.Type == "renko" {
		step := 0.01
		if len(a.bars) > 0 {
			step = max(math.Pow(10, -float64(a.chartDecimals(a.bars[len(a.bars)-1].C))), 1e-8)
		}
		row(c, "砖块大小", func() {
			ui.NumberInput(c.Key("renko-box"), &st.RenkoBox, 0, 1e12, step).Width(170).Shrink(0).Label(lang.T("砖块大小"))
			ui.Text(c, lang.T("0 为自动 (ATR)")).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		})
	}

	section(c, t, "颜色")
	row(c, "快速配色", func() {
		def := paletteFor(t.Dark)
		if ui.Button(c, lang.T("绿涨红跌")).Clicked() {
			st.colors(hexColor{}, hexColor{}, hexColor{})
		}
		if ui.Button(c, lang.T("红涨绿跌")).Clicked() {
			st.colors(hexColor(def.down), hexColor(def.up), hexColor{})
		}
		if ui.Button(c, lang.T("白涨黑跌")).Clicked() {
			st.mono(t.Dark)
		}
	})
	checkRow(c, &st.Body, "实体", func() { a.upDown(c, "实体", &st.Up, &st.Down, paletteFor(t.Dark).up, paletteFor(t.Dark).down) })
	checkRow(c, &st.Borders, "边框", func() { a.upDown(c, "边框", &st.BorderUp, &st.BorderDown, k.up, k.down) })
	checkRow(c, &st.Wick, "影线", func() { a.upDown(c, "影线", &st.WickUp, &st.WickDown, k.up, k.down) })
	row(c, "折线和面积", func() { a.well(c, "折线", st.Line.or(k.accent), func(h hexColor) { st.Line = h }) })
	// What reads on the chart in the up and down colors: the last price's
	// label and line, the legend, the top bar's price, the watchlist's moves.
	row(c, "标签和文字", func() {
		a.dropdown(c, "标签和文字", inkModes, st.Ink, func(v string) { st.Ink = v }).
			Tooltip(lang.T("价格标签、图例和涨跌数字用的颜色；实体颜色和背景太接近时，自动换成边框色"))
	})
	if st.Ink == "custom" {
		row(c, "文字颜色", func() {
			auto := *st
			auto.Ink = ""
			def := k.withInk(&auto, st.Background.or(k.bg))
			a.upDown(c, "文字", &st.InkUp, &st.InkDown, def.upInk, def.downInk)
		})
	}
	checkRow(c, &st.PrevClose, "按前收盘价着色", nil)

	section(c, t, "显示")
	checkRow(c, &st.Volume, "成交量", nil)
	row(c, "价格精度", func() {
		a.dropdown(c, "价格精度", precisions, strconv.Itoa(st.Precision), func(v string) { st.Precision, _ = strconv.Atoi(v) })
	})
	ui.Row(c).FillWidth().MinHeight(40).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c.Key("check-单击 K 线打开分时"), &st.ClickIntraday, lang.T("单击 K 线打开分时")).
			Tooltip(lang.T("日线上双击一根 K 线总能打开那天的分时；勾上后单击也行"))
	})
}

// chartPage is the chart's own face: its background, lines, legend and
// margins.
func (a *application) chartPage(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	section(c, t, "背景和网格")
	row(c, "背景", func() { a.well(c, "背景", st.Background.or(k.bg), func(h hexColor) { st.Background = h }) })
	checkRow(c, &st.VertGrid, "垂直网格线", func() {
		a.well(c, "垂直网格线颜色", st.VertColor.or(k.grid), func(h hexColor) { st.VertColor = h })
	})
	checkRow(c, &st.HorzGrid, "水平网格线", func() {
		a.well(c, "水平网格线颜色", st.HorzColor.or(k.grid), func(h hexColor) { st.HorzColor = h })
	})
	checkRow(c, &st.Breaks, "交易日分隔线", func() {
		a.well(c, "分隔线颜色", st.BreakColor.or(k.breaks()), func(h hexColor) { st.BreakColor = h })
		a.dropdown(c, "分隔线线型", crossStyles, st.BreakStyle, func(v string) { st.BreakStyle = v }).Width(120)
		a.dropdown(c, "分隔线粗细", lineWidths, strconv.Itoa(st.BreakWidth), func(v string) { st.BreakWidth, _ = strconv.Atoi(v) }).Width(96)
	})
	row(c, "十字光标", func() {
		a.well(c, "十字光标颜色", st.Cross.or(k.cross), func(h hexColor) { st.Cross = h })
		a.dropdown(c, "十字光标线型", crossStyles, st.CrossStyle, func(v string) { st.CrossStyle = v }).Width(120)
	})
	checkRow(c, &st.Watermark, "水印", nil)

	section(c, t, "图例")
	checkRow(c, &st.Title, "商品名称和周期", nil)
	if st.Title {
		ui.Row(c).FillWidth().MinHeight(34).Padding(0, 0, 0, checkW).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c.Key("check-商品图标"), &st.Logo, lang.T("商品图标"))
		})
	}
	checkRow(c, &st.Values, "开高低收", nil)
	checkRow(c, &st.Change, "K线涨跌", nil)
	checkRow(c, &st.VolumeValue, "成交量", nil)

	section(c, t, "边距")
	margin := func(name string, v *float64, hi float64, unit string) {
		row(c, name, func() {
			ui.NumberInput(c.Key("margin-"+name), v, 0, hi, 1).Width(170).Shrink(0).Label(lang.T(name))
			ui.Text(c, lang.T(unit)).FontSize(13).TextColor(t.TextMuted)
		})
	}
	margin("顶部", &st.TopMargin, 40, "%")
	margin("底部", &st.BottomMargin, 60, "%")
	margin("右侧", &st.RightBars, 200, "根K线")
	checkRow(c, &st.LockEdges, "拖动和缩放不越过首尾K线", nil)
}

// scalesPage is the price and time axes: how they scale, what they label,
// and the time they tell.
func (a *application) scalesPage(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	section(c, t, "价格坐标")
	row(c, "坐标模式", func() { a.dropdown(c, "坐标模式", scaleModes, st.Scale, func(v string) { st.Scale = v }) })
	row(c, "自动和对数按钮", func() {
		a.dropdown(c, "自动和对数按钮", buttonModes, st.Buttons, func(v string) { st.Buttons = v })
	})
	row(c, "坐标文字", func() {
		a.well(c, "坐标文字颜色", st.TextColor.or(k.muted), func(h hexColor) { st.TextColor = h })
		a.dropdown(c, "坐标文字大小", textSizes, strconv.Itoa(int(st.TextSize)), func(v string) { st.TextSize, _ = strconv.ParseFloat(v, 64) }).Width(120)
	})
	checkRow(c, &st.NoOverlap, "无重叠标签", nil)

	section(c, t, "价格标签和价格线")
	row(c, "最新价", func() { a.dropdown(c, "最新价", lastPrices, st.LastPrice, func(v string) { st.LastPrice = v }) })
	row(c, "可见范围的高低点", func() {
		ui.Checkbox(c.Key("check-高低点K线旁"), &st.HighLowMarks, lang.T("K 线旁")).
			Tooltip(lang.T("在最高那根 K 线的上影线顶端、最低那根的下影线底端标出价格，跟着 K 线走"))
		ui.Checkbox(c.Key("check-高低点价格轴上"), &st.HighLow, lang.T("价格轴上"))
	})
	checkRow(c, &st.Countdown, "当前K线结束倒计时", nil)
	checkRow(c, &st.IndValues, "指标最新值", nil)

	section(c, t, "时间")
	row(c, "时区", func() { a.dropdown(c, "时区", timeZones, st.Zone, func(v string) { st.Zone = v }) })
	row(c, "一天的起点", func() {
		a.dropdown(c, "一天的起点", dayStarts(st), st.BreakZone, func(v string) { st.BreakZone = v }).Width(300).
			Tooltip(lang.T("自选和顶栏里币安交易对的涨跌幅从这个时刻的价格算起（搜索结果是 24 小时）；交易日分隔线也画在这个时刻，只在 1 天以下的周期画。美股、期货、A 股、港股跟昨收比，分隔线按各自的交易时段画，不看这里"))
	})
	row(c, "日期格式", func() {
		a.dropdown(c, "日期格式", dateFormats, st.DateFormat, func(v string) { st.DateFormat = v })
	})
	clock := ""
	if st.Clock12 {
		clock = "12"
	}
	row(c, "时间格式", func() { a.dropdown(c, "时间格式", clocks, clock, func(v string) { st.Clock12 = v == "12" }) })
	checkRow(c, &st.Weekday, "标签上的星期几", nil)
}

// dayStarts are when a day may begin for the day lines. UTC's midnight
// reads in the chart's time too, unless the chart tells time in UTC.
func dayStarts(st *style) []option {
	utc := lang.T("UTC 0 点（币安日线开盘）")
	now := time.Now().UTC()
	if at := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).In(st.loc()); at.Hour() != 0 || at.Minute() != 0 {
		utc = lang.F("UTC 0 点（图表时间 %s，币安日线开盘）", at.Format("15:04"))
	}
	return []option{{"", "图表时区 0 点"}, {"utc", utc}}
}

// dataPage is the 快期 account China's futures come with, from
// Shinnytech's market data (天勤).
func (a *application) dataPage(c *ui.Context, t *ui.Theme, k palette) {
	section(c, t, "国内期货")
	sectionNote(c, t, "上期所、大商所、郑商所、中金所、广期所和上期能源的期货，行情来自信易科技（天勤），要一个免费的快期账号。搜 au、黄金、hj 都能找到主力连续，具体合约写 SHFE:au2606。")
	row(c, "快期账号", func() {
		ui.TextInput(c.Key("tq-user"), &a.set.TqUser).Grow(1).MinWidth(0).Height(32).FontSize(13).
			Background(k.field).Placeholder(lang.T("手机号、邮箱或用户名")).Label(lang.T("快期账号"))
	})
	row(c, "密码", func() {
		ui.TextInput(c.Key("tq-pass"), &a.set.TqPass).Password().Grow(1).MinWidth(0).Height(32).FontSize(13).
			Background(k.field).Label(lang.T("快期密码"))
	})
	ui.Column(c).FillWidth().Padding(4, 0, 0, 162).Gap(6).Children(func() {
		ui.Text(c, lang.T("账号和密码原样存在这台电脑的 OpenBar 设置文件里，只用来登录天勤行情。")).FontSize(12).TextColor(t.TextMuted)
		ui.Link(c, lang.T("没有账号？到信易科技免费注册"), "https://www.shinnytech.com/register-intro/")
	})
	a.oandaSettings(c, t, k)
}

// oandaEnvs are the two accounts OANDA takes: the practice one, and the live.
var oandaEnvs = []option{{"practice", "模拟盘"}, {"live", "实盘"}}

// oandaSettings is the OANDA account the bars and prices come from: its
// environment, token and account. 确认 reads its markets again.
func (a *application) oandaSettings(c *ui.Context, t *ui.Theme, k palette) {
	o := &a.set.Oanda
	env := "practice"
	if o.Live {
		env = "live"
	}
	section(c, t, "OANDA")
	sectionNote(c, t, "OANDA 账户的外汇、金属和 CFD，K 线和价格都来自 OANDA 中间价；填好 Token 和账号后确认，搜索里会出现这个账户的全部品种。")
	row(c, "环境", func() { a.dropdown(c, "环境", oandaEnvs, env, func(v string) { o.Live = v == "live" }) })
	row(c, "账号", func() {
		ui.TextInput(c.Key("oanda-account"), &o.Account).Grow(1).MinWidth(0).Height(32).FontSize(13).FontFeatures("tnum").Background(k.field).Label(lang.T("账号"))
	})
	row(c, "API Token", func() {
		ui.TextInput(c.Key("oanda-token"), &o.Token).Grow(1).MinWidth(0).Height(32).FontSize(13).Background(k.field).Label(lang.T("API Token"))
	})
	ui.Column(c).FillWidth().Padding(4, 0, 0, 162).Gap(6).Children(func() {
		ui.Text(c, lang.T("Token 在 OANDA 后台「管理 API 访问」里生成，只存在这台电脑的设置文件里。")).FontSize(12).TextColor(t.TextMuted)
	})
}

// apiPage is the local HTTP API that AI assistants and scripts on this
// machine drive the charts through.
func (a *application) apiPage(c *ui.Context, t *ui.Theme, k palette) {
	section(c, t, "本地 AI / Agent 接口")
	sectionNote(c, t, "供本机 AI 助手或脚本读取图表状态、K 线、截图，并切换品种、添加警报、画线与记录交易笔记。仅监听 127.0.0.1 本机回环地址，不会暴露到局域网。")
	checkRow(c, &a.set.LocalAPI, "启用本地 HTTP API（仅限 127.0.0.1）", nil)
	_, portOK := validatePortInput(a.apiPortInput)
	row(c, "API 端口", func() {
		ui.TextInput(c.Key("local-api-port"), &a.apiPortInput).Width(120).Height(32).FontSize(13).FontFeatures("tnum").
			Background(k.field).Placeholder("19836").Label(lang.T("API 端口"))
		if !portOK {
			ui.Text(c, lang.T("端口需为 1024–65535 的整数，留空默认 19836")).FontSize(12).TextColor(k.down).Grow(1).MinWidth(0)
		} else {
			ui.Text(c, lang.T("默认 19836，点「确认」后生效")).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		}
	})
	row(c, "状态", func() {
		dotCol, statusText := k.muted, lang.T("未启用")
		switch {
		case a.api != nil && a.apiAddr != "":
			dotCol = paletteFor(t.Dark).up
			statusText = lang.F("运行中：http://%s", a.apiAddr)
		case a.apiErr != "":
			dotCol = k.down
			statusText = lang.F("启动失败：%s", a.apiErr)
		}
		ui.Box(c).Size(8, 8).Radius(4).Shrink(0).Background(dotCol)
		ui.Text(c, statusText).FontSize(12.5).FontFeatures("tnum").TextColor(t.Text).Grow(1).MinWidth(0)
	})
	section(c, t, "可用接口")
	ui.Column(c).FillWidth().MaxWidth(noteW).Padding(10, 12).Gap(8).Radius(6).Background(k.field).Children(func() {
		for _, g := range []struct{ method, paths string }{
			{"GET", "/api/state  /api/bars  /api/export.csv  /api/snapshot.png  /api/notes"},
			{"POST", "/api/chart  /api/alert  /api/drawing  /api/notes"},
			{"MCP", "POST /mcp"},
		} {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Text(c, g.method).FontSize(11.5).FontWeight(700).TextColor(k.accent).Width(40).Shrink(0)
				ui.Text(c, g.paths).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0)
			})
		}
	})
	section(c, t, "MCP")
	sectionNote(c, t, "Claude Code 等 MCP 客户端可把 OpenBar 当工具用：读图表状态、K 线、足迹、GEX、永续的持仓量与资金费率、爆仓和爆仓价位估算。先启用上面的本地 API，再在终端运行：")
	cmd := "claude mcp add --transport http openbar http://127.0.0.1:" + strconv.Itoa(localAPIPort(a.set.LocalAPIPort)) + "/mcp"
	ui.Row(c).FillWidth().MaxWidth(noteW).Padding(8, 12).Gap(10).AlignItems(ui.Center).Radius(6).Background(k.field).Children(func() {
		ui.Text(c, cmd).FontSize(12).FontFeatures("tnum").TextColor(t.Text).Grow(1).MinWidth(0)
		if ui.Button(c.Key("mcp-copy"), lang.T("复制")).Clicked() {
			c.Services().WriteClipboard(cmd)
			a.notify(lang.T("已复制"), "")
		}
	})
	ui.Text(c, lang.F("工具：%s", mcpToolNames())).FontSize(12).TextColor(t.TextMuted).MaxWidth(noteW).Padding(6, 0, 0, 0)
}

// syncPage carries the setup to other machines: in a file exported and
// imported, or through a folder they all sync.
func (a *application) syncPage(c *ui.Context, t *ui.Theme, k palette) {
	section(c, t, "配置文件")
	sectionNote(c, t, "自选、版面、指标模板、画线、警报、笔记和自己的指标脚本存成一个文件，在另一台电脑上导入。快期账号和本地接口留在这台电脑上。")
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, lang.T("导出配置…")).Clicked() {
			a.later = append(a.later, a.exportBundle)
		}
		if ui.Button(c, lang.T("导入配置…")).Clicked() {
			a.later = append(a.later, a.importBundle)
		}
	})

	section(c, t, "同步文件夹")
	sectionNote(c, t, "每台电脑都选同一个由 iCloud 云盘、OneDrive、Dropbox 或 Syncthing 同步的文件夹：一台改了设置，别的电脑几秒后跟着变。不用账号，也不经过服务器。")
	row(c, "文件夹", func() {
		dir := a.set.SyncDir
		if dir == "" {
			dir = lang.T("未设置")
		}
		ui.Text(c, dir).FontSize(12.5).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Tooltip(dir)
		if ui.Button(c, lang.T("选择…")).Label(lang.T("选择同步文件夹")).Clicked() && a.syncer.pickDir != nil {
			a.later = append(a.later, func() {
				switch dir, err := a.syncer.pickDir(); {
				case err != nil:
					a.syncer.err = err.Error()
				case dir != "":
					a.chooseSyncDir(dir)
				}
			})
		}
		if a.set.SyncDir != "" && ui.Button(c, lang.T("停止同步")).Clicked() {
			a.later = append(a.later, a.stopSync)
		}
	})
	if o := a.syncer.offer; o != nil {
		ui.Column(c).FillWidth().MaxWidth(noteW).Margin(6, 0, 0, 0).Padding(10, 12).Gap(8).Radius(6).
			Background(k.field).Border(1, k.line).Children(func() {
			ui.Text(c, lang.F("这个文件夹里已经有一份 %s 存的配置。用哪一份？", o.b.Saved.Local().Format("2006-01-02 15:04"))).FontSize(12.5)
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, lang.T("用文件夹里的")).Clicked() {
					a.later = append(a.later, func() { a.settleOffer(true) })
				}
				if ui.Button(c, lang.T("用这台电脑的")).Clicked() {
					a.later = append(a.later, func() { a.settleOffer(false) })
				}
				if ui.Button(c, lang.T("取消")).Label(lang.T("不同步这个文件夹")).Clicked() {
					a.syncer.offer = nil
				}
			})
		})
	}
	if a.set.SyncDir != "" && !a.set.SyncAt.IsZero() {
		row(c, "上次同步", func() {
			ui.Text(c, a.set.SyncAt.Local().Format("2006-01-02 15:04:05")).FontSize(12.5).FontFeatures("tnum").TextColor(t.TextMuted)
		})
	}
	if a.syncer.err != "" {
		ui.Text(c, a.syncer.err).FontSize(12).TextColor(k.down).MaxWidth(noteW).Padding(0, 0, 8, 0)
	}
}

// tradePage configures live trading's review dialogs and the strategy
// signal webhook. Both are kept in this machine's settings.
func (a *application) tradePage(c *ui.Context, t *ui.Theme, k palette) {
	section(c, t, "下单确认")
	sectionNote(c, t, "关闭后对应操作不再显示核对对话框，点击即直接提交；总开关关闭时全部跳过。")
	checkRow(c, &a.confirmAll, "启用下单确认", nil)
	// Each action's own, under the switch that skips them all.
	for _, it := range []struct {
		on   *bool
		name string
	}{{&a.confirmBuy, "买入确认"}, {&a.confirmSell, "卖出确认"}, {&a.confirmClose, "平仓确认"}, {&a.confirmStop, "止盈止损确认"}, {&a.confirmCancel, "撤单确认"}} {
		ui.Row(c).FillWidth().MinHeight(34).Padding(0, 0, 0, checkW).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c.Key("check-"+it.name), it.on, lang.T(it.name)).Disabled(!a.confirmAll)
		})
	}

	section(c, t, "策略信号通知")
	sectionNote(c, t, "启用的策略在新收盘 K 线出现信号时，向指定地址发送一条 TradingView 风格的 JSON 警报。")
	checkRow(c, &a.set.AutoTrade.SignalHook, "启用策略信号 Webhook", nil)
	row(c, "信号 Webhook", func() {
		ui.TextInput(c.Key("signal-webhook"), &a.set.AutoTrade.SignalWebhook).
			Grow(1).MinWidth(0).Height(32).FontSize(13).Background(k.field).
			Placeholder("https://").Label(lang.T("信号 Webhook"))
	})
	ui.Text(c, lang.T("格式：ticker、action、price、time、strategy 等字段；发送失败不影响下单。")).
		FontSize(12).TextColor(t.TextMuted).Padding(2, 0, 0, 162)
}
