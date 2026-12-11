package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

type searchFilter struct{ query, kind, exchange string }

// filter is what the search for q shows: in the symbol search, the category
// and exchange picked last, kept in the settings as TradingView keeps them;
// in the watchlist's, the section opened whole.
func (a *application) filter(q string) searchFilter {
	if a.symSearch {
		return searchFilter{q, a.set.SearchKind, a.set.SearchExchange}
	}
	return searchFilter{q, a.searchKind, ""}
}

// oandaSections are OANDA's own, as the search parts them: its pairs, the
// CFDs that track an index, and the rest of its CFDs and metals.
var oandaSections = []watchSection{
	{"oanda_forex", "OANDA 外汇"},
	{"oanda_index", "OANDA 指数"},
	{"oanda_commodity", "OANDA 商品"},
}

// bqSectionsOf is biquote's kinds as the sections the search files them in.
func bqSectionsOf(kinds map[string]string) map[string]string {
	out := make(map[string]string, len(kinds))
	for id, kind := range kinds {
		if sec := bqKindSection(kind); sec != "" {
			out[id] = sec
		}
	}
	return out
}

// bqSections are biquote's own kinds, as the venue names them, in the order
// the filters show them.
var bqSections = []watchSection{
	{"bq_forex", "biquote 外汇"},
	{"bq_stock", "biquote 股票"},
	{"bq_crypto", "biquote 加密"},
	{"bq_commodity", "biquote 商品"},
	{"bq_index", "biquote 指数"},
}

// bqKindSection is the section biquote's kind goes in, "" for a kind we do
// not know.
func bqKindSection(kind string) string {
	switch kind {
	case "Forex":
		return "bq_forex"
	case "Stock":
		return "bq_stock"
	case "Crypto":
		return "bq_crypto"
	case "Commodity":
		return "bq_commodity"
	case "Index":
		return "bq_index"
	}
	return ""
}

// sectionLabel is the name a section shows under, a data source's own kind
// among them and one of ours where the search parts one out.
func sectionLabel(key string) string {
	for _, list := range [][]watchSection{sections, bqSections, oandaSections} {
		if i := slices.IndexFunc(list, func(s watchSection) bool { return s.key == key }); i >= 0 {
			return list[i].label
		}
	}
	return key
}

var searchVenues = []struct {
	option
	kinds string
}{
	{option{"Binance", "Binance"}, "crypto perp"},
	{option{"Bybit", "Bybit"}, "crypto perp"},
	{option{"MEXC", "MEXC"}, "crypto perp"},
	{option{"CME", "CME"}, "futures"},
	{option{"SHFE", "上期所"}, "futures"},
	{option{"DCE", "大商所"}, "futures"},
	{option{"CZCE", "郑商所"}, "futures"},
	{option{"CFFEX", "中金所"}, "futures"},
	{option{"GFEX", "广期所"}, "futures"},
	{option{"INE", "上期能源"}, "futures"},
	{option{"US", "美股"}, "us"},
	{option{"CBOE", "Cboe"}, "us"},
	{option{"SSE", "上交所"}, "cn"},
	{option{"SZSE", "深交所"}, "cn"},
	{option{"HKEX", "港交所"}, "hk"},
	{option{"KRX", "韩国交易所"}, "kr"},
	{option{"TSE", "东京证券交易所"}, "jp"},
	{option{"BQ", "BQ"}, "bq"},
	{option{"OANDA", "OANDA"}, "oanda"},
}

func symbolExchange(sym string) string {
	if market.IsBiquote(sym) {
		return "BQ"
	}
	if market.IsOanda(sym) {
		return "OANDA"
	}
	if ex, ok := market.ExchangeOf(sym); ok {
		return ex.Name
	}
	ex, _, _ := strings.Cut(sym, ":")
	return ex
}

// browseHits is the app's version, adding the data-source markets it has read.
func (a *application) browseHits(pairs []market.Ticker, watch []string) []market.Ticker {
	return browseHits(pairs, watch, a.bqList, a.oandaList)
}

// catOfSection is the asset class a search section belongs to: the watchlist's
// own, the perpetuals among the coins, and the venues' own kinds.
func catOfSection(key string) string {
	switch key {
	case "crypto", "perp", "bq_crypto":
		return "crypto"
	case "us", "cn", "hk", "kr", "bq_stock":
		return "stock"
	case "bq_index", "index", "oanda_index":
		return "index"
	case "fx", "bq_forex", "oanda", "oanda_forex":
		return "forex"
	case "futures":
		return "futures"
	case "bq_commodity", "oanda_commodity":
		return "commodity"
	}
	return ""
}

func browseHits(pairs []market.Ticker, watch []string, extra ...[]market.Instrument) []market.Ticker {
	byID := make(map[string]market.Ticker, len(pairs))
	for _, pair := range pairs {
		byID[pair.Symbol] = pair
	}
	seen := make(map[string]bool, len(pairs)+len(watch))
	var hits []market.Ticker
	add := func(h market.Ticker) {
		if !seen[h.Symbol] {
			seen[h.Symbol] = true
			hits = append(hits, h)
		}
	}
	for _, sym := range watch {
		h := byID[sym]
		h.Symbol = sym
		add(h)
	}
	for _, in := range localMarkets {
		add(market.Ticker{Symbol: in.ID})
	}
	for _, list := range extra {
		for _, in := range list {
			add(market.Ticker{Symbol: in.ID})
		}
	}
	for _, in := range market.PopularOnly() {
		add(market.Ticker{Symbol: in.ID})
	}
	usd := dollars(pairs)
	slices.SortStableFunc(pairs, func(a, b market.Ticker) int { return cmp.Compare(usd(b), usd(a)) })
	for _, pair := range pairs {
		add(pair)
	}
	return hits
}

func (a *application) searchGroups(f searchFilter) []hitGroup {
	groups := a.foundFor(f.query).groups
	if f.kind == "" && f.exchange == "" {
		return groups
	}
	var filtered []hitGroup
	for _, g := range groups {
		if f.kind != "" && g.sec.key != f.kind {
			continue
		}
		if f.exchange != "" {
			var hits []market.Ticker
			for _, h := range g.hits {
				if symbolExchange(h.Symbol) == f.exchange {
					hits = append(hits, h)
				}
			}
			g.hits = hits
		}
		if len(g.hits) > 0 {
			filtered = append(filtered, g)
		}
	}
	return filtered
}

func (a *application) symbolFilters(c *ui.Context, t *ui.Theme, k palette, field ui.Element) {
	pill := func(key, label string, on bool) bool {
		b := ui.ButtonBase(c.Key(key)).Height(25).PaddingX(8).Center().Radius(12).Cursor(ui.CursorPointer).Label(lang.T(label)).AccessSelected(on)
		ink := t.TextMuted
		switch {
		case on:
			b.Background(k.chosen)
			ink = k.accent
		case b.Hovered():
			b.Background(k.hover)
			ink = t.Text
		}
		return b.Children(func() { ui.Text(c, lang.T(label)).FontSize(12).TextColor(ink).SingleLine() }).Clicked()
	}
	ui.Row(c.Key("market-filters")).FillWidth().Shrink(0).Wrap().Padding(0, 20, 6, 20).Gap(4).Children(func() {
		category := func(key, label string) {
			if pill("category-"+key, label, a.set.SearchKind == key) {
				if a.set.SearchKind != key {
					a.set.SearchKind, a.set.SearchExchange = key, ""
					a.save()
				}
				field.Focus()
			}
		}
		category("", "全部")
		for _, sec := range sections {
			category(sec.key, sec.label)
		}
	})
	var venues []option
	for _, ex := range searchVenues {
		if a.set.SearchKind == "" || slices.Contains(strings.Fields(ex.kinds), a.set.SearchKind) {
			venues = append(venues, ex.option)
		}
	}
	if len(venues) < 2 {
		return
	}
	ui.Row(c.Key("exchange-filters")).FillWidth().Shrink(0).Wrap().Padding(0, 20, 6, 20).Gap(4).Children(func() {
		exchange := func(key, label string) {
			if pill("exchange-"+key, label, a.set.SearchExchange == key) {
				if a.set.SearchExchange != key {
					a.set.SearchExchange = key
					a.save()
				}
				field.Focus()
			}
		}
		exchange("", "全部交易所")
		for _, ex := range venues {
			exchange(ex.key, ex.label)
		}
	})
}

// symbolSearch is the search over the charts, as TradingView's: opened by
// a click on the market's name in the top bar, by ⌘K, or by typing a letter
// or a digit with nothing else taking the keys, the watchlist shown or not.
// A market picked shows on the chart and the search closes, the watchlist
// left as it is; the button on its row watches it or takes it off. It edits
// the watchlist's query, which it empties as it closes.
func (a *application) symbolSearch(c *ui.Context, t *ui.Theme, k palette) {
	if !a.symSearch {
		if a.symShown { // closed by Escape or a click beside it
			a.symShown = false
			a.symSearchCompare, a.symTab = false, -1
			a.pendTab = nil // a tab left unpicked is not made
			a.clearSearch()
		}
		return
	}
	first := !a.symShown
	a.symShown = true
	compare := a.symSearchCompare
	_, wh := c.Size()
	dialogBase(c.Key("symbol-search"), &a.symSearch, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.45))
		panelLabel := lang.T("搜索品种")
		if compare {
			panelLabel = lang.T("对比品种")
		}
		panel.Width(620).Height(min(600, wh-48)).Radius(10).Background(k.bg).Border(1, k.line).
			Shadow(0, 12, 40, 0, ui.RGBA(0, 0, 0, 0.35)).Label(panelLabel)
		ui.Column(c).FillWidth().FillHeight().Children(func() {
			closeDialog := func() { a.symSearch, a.symSearchCompare, a.symTab = false, false, -1 }
			if compare {
				dialogHeader(c, t, k, "对比品种", "关闭对比", closeDialog)
			} else {
				dialogHeader(c, t, k, "搜索品种", "关闭搜索", closeDialog)
			}
			var field ui.Element
			ui.Box(c).FillWidth().Shrink(0).Padding(0, 20, 10, 20).Children(func() {
				field = a.searchBox(c, t, k)
				if first {
					field.Focus()
				}
			})
			a.symbolFilters(c, t, k, field)
			if compare && len(a.compares) > 0 {
				ui.Row(c.Key("compare-pills")).FillWidth().Shrink(0).Wrap().Padding(0, 20, 8, 20).Gap(6).AlignItems(ui.Center).Children(func() {
					for _, cs := range a.compares {
						sym := cs.Symbol
						name := a.compareDisplayName(sym)
						col := cs.color()
						ui.Row(c.Key("cmp-pill-"+sym)).Height(26).Padding(0, 4, 0, 8).Gap(6).AlignItems(ui.Center).Radius(13).
							Background(k.field).Border(1, k.line).Children(func() {
							ui.Box(c).Size(8, 8).Radius(4).Shrink(0).Background(col)
							ui.Text(c, name).FontSize(12).FontWeight(500).TextColor(t.Text).SingleLine()
							x := ui.ButtonBase(c.Key("cmp-pill-del-"+sym)).Size(18, 18).Shrink(0).Center().Radius(9).Cursor(ui.CursorPointer).
								Label(lang.F("移除对比 %s", name)).Tooltip(lang.T("移除对比"))
							if x.Hovered() {
								x.Background(k.hover)
							}
							if x.Children(func() { ui.Icon(c, clearIcon).Size(10, 10).TextColor(t.TextMuted) }).Clicked() {
								a.afterBuild(func() { a.removeCompare(sym) })
							}
						})
					}
				})
			}
			a.results(c, t, k)
		})
	})
}

// navShortcuts are the keys that go through the watchlist and open the
// symbol search, as TradingView's: Space and ↓ show the next market on the
// chart, Shift+Space and ↑ the one before; ⌘1 to ⌘9 a tab; ⌘K, or a letter or 0 typed,
// opens the search with it, and a digit 1 to 9 the box switching the bar
// size (ivQuick), which hands a stock's code on to the search. None of them is taken from a dialog, from text
// being typed or from a drawing being drawn, moved or edited.
func (a *application) navShortcuts(c *ui.Context) {
	if a.modalOpen() {
		return
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, func() { a.openSymSearch("") })
	c.OnWindowShortcut(ui.Cmd, ui.KeyT, func() { a.afterBuild(func() { a.tabMenu = true }) })
	// ⌘/Ctrl and a digit show a tab, as in a browser: 1 to 8 that one, 9 the last.
	for key := ui.Key1; key <= ui.Key9; key++ {
		c.OnWindowShortcut(ui.Cmd, key, func() {
			i := int(key - ui.Key1)
			if key == ui.Key9 {
				i = len(a.tabs) - 1
			}
			a.afterBuild(func() { a.showTab(i) })
		})
	}
	c.OnWindowShortcut(ui.Alt, ui.KeyA, func() { a.openAlerts(0) })
	c.OnWindowShortcut(ui.Alt, ui.KeyB, func() { a.openStrategyTester(0) })
	c.OnWindowShortcut(ui.Alt, ui.KeyD, a.toggleOrderBook)
	c.OnWindowShortcut(ui.Alt, ui.KeyG, a.openGoto)
	c.OnWindowShortcut(ui.Alt, ui.KeyN, a.openNotes)
	c.OnWindowShortcut(ui.Alt, ui.KeyO, a.openTree)
	c.OnWindowShortcut(ui.Alt, ui.KeyS, a.openScreener)
	c.OnWindowShortcut(ui.Alt, ui.KeyW, a.toggleWatchCurrent)
	if a.typing() || a.sel != 0 || a.creating != nil || a.drag != dragNone {
		return
	}
	for _, s := range []struct {
		mods ui.Modifiers
		key  ui.Key
		by   int
	}{{0, ui.KeySpace, 1}, {0, ui.KeyDown, 1}, {ui.Shift, ui.KeySpace, -1}, {0, ui.KeyUp, -1}} {
		c.OnWindowShortcut(s.mods, s.key, func() { a.stepWatch(s.by) })
	}
	typed := func(mods ui.Modifiers, key ui.Key, s string) {
		c.OnWindowShortcut(mods, key, func() { a.openSymSearch(s) })
	}
	for key := ui.KeyA; key <= ui.KeyZ; key++ {
		s := string(rune('a' + int(key-ui.KeyA)))
		typed(0, key, s)
		typed(ui.Shift, key, strings.ToUpper(s))
	}
	typed(0, ui.Key0, "0")
	for key := ui.Key1; key <= ui.Key9; key++ {
		d := string(rune('0' + int(key-ui.Key0)))
		c.OnWindowShortcut(0, key, func() { a.openIntervalQuick(d) })
	}
}

// modalOpen is whether a dialog takes the keys.
func (a *application) modalOpen() bool {
	return a.dialog || a.indList || a.indDialog || a.drawDialog || a.ed != nil || a.intra != nil || a.symSearch || a.ivq.open || a.alertsOpen || a.gotoOpen || a.treeOpen || a.replay.sim.ReportOpen || a.set.Paper.Acct.ReportOpen || a.stratOpen || a.scr.Open || a.notesOpen || a.trading.Open || a.realTrade.ReportOpen || a.realTrade.Pending != nil || a.realTrade.Editing != nil
}

// typing is whether text is being typed outside a dialog: in the search,
// or a name for a list, a section, a template or a workspace.
func (a *application) typing() bool {
	return a.qb.focused || a.naming.what != "" || a.tplNaming || a.wsNaming
}
