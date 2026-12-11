package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

// The watchlist goes by market: coins, futures and US stocks each under a
// heading of their own, in the order the headings were dragged to. A click
// on a heading folds its section away or opens it; rows drag up and down
// within their section.

type watchSection struct{ key, label string }

// sections are the markets the watchlist parts, in their first order.
var sections = []watchSection{{"crypto", "加密货币"}, {"perp", "永续合约"}, {"futures", "期货"}, {"fx", "外汇"}, {"us", "美股"},
	{"cn", "A股"}, {"hk", "港股"}, {"kr", "韩股"}, {"jp", "日股"}}

// sectionOf is the section a market goes in.
func sectionOf(sym string) string {
	switch {
	case strings.HasPrefix(sym, "CME:"), market.IsCnFuture(sym):
		return "futures"
	case strings.HasPrefix(sym, "FX:"):
		return "fx"
	case strings.HasPrefix(sym, "US:"), strings.HasPrefix(sym, "CBOE:"):
		return "us"
	case strings.HasPrefix(sym, "SSE:"), strings.HasPrefix(sym, "SZSE:"):
		return "cn"
	case strings.HasPrefix(sym, "HKEX:"):
		return "hk"
	case strings.HasPrefix(sym, "KRX:"):
		return "kr"
	case strings.HasPrefix(sym, "TSE:"), sym == "TVC:NI225":
		return "jp"
	case market.IsBiquote(sym):
		return "bq"
	case market.IsOanda(sym):
		return "oanda"
	case market.IsPerp(sym):
		return "perp"
	}
	return "crypto"
}

// sectionOrder is the sections in the order the settings keep. One they do
// not name (one added since: the perpetuals) goes after the one it follows
// at first, the perpetuals after the coins.
func (a *application) sectionOrder() []watchSection {
	var out []watchSection
	for _, k := range a.set.Sections {
		i := slices.IndexFunc(sections, func(s watchSection) bool { return s.key == k })
		if i >= 0 && !slices.Contains(out, sections[i]) {
			out = append(out, sections[i])
		}
	}
	for i, s := range sections {
		if slices.Contains(out, s) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(out, sections[i-1]) + 1
		}
		out = slices.Insert(out, at, s)
	}
	return out
}

// A watchDeck is a watchlist of the user's own, as TradingView's lists:
// sections named as they like, any market in any of them, in the order
// dragged. Folded are the sections folded away, by name.
type watchDeck struct {
	Name   string
	Groups []watchGroup `json:",omitempty"`
	Folded []string     `json:",omitempty"`
}

type watchGroup struct {
	Name    string
	Symbols []string `json:",omitempty"`
}

func cloneGroups(gs []watchGroup) []watchGroup {
	out := slices.Clone(gs)
	for i := range out {
		out[i].Symbols = slices.Clone(out[i].Symbols)
	}
	return out
}

// deck is the user's own watchlist shown, nil for the one by market.
func (a *application) deck() *watchDeck {
	i := slices.IndexFunc(a.set.WatchDecks, func(d watchDeck) bool { return d.Name == a.set.ActiveDeck })
	if a.set.ActiveDeck == "" || i < 0 {
		return nil
	}
	return &a.set.WatchDecks[i]
}

// watchedSymbols are the markets of the watchlist shown, each once: those
// whose quotes and day's opens come.
func (a *application) watchedSymbols() []string {
	d := a.deck()
	if d == nil {
		return slices.Clone(a.set.Watch)
	}
	var out []string
	for _, g := range d.Groups {
		for _, s := range g.Symbols {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

func (a *application) watched(sym string) bool { return slices.Contains(a.watchedSymbols(), sym) }

func (a *application) toggleWatchCurrent() {
	base, _ := a.names(a.symbol)
	if a.watched(a.symbol) {
		a.unwatch(a.symbol)
		a.notify(lang.F("已把 %s 移出自选", base), "")
	} else {
		a.watch(a.symbol)
		a.notify(lang.F("已把 %s 加入自选", base), "")
	}
}

// foldedList is where the watchlist shown keeps its sections folded away.
func (a *application) foldedList() *[]string {
	if d := a.deck(); d != nil {
		return &d.Folded
	}
	return &a.set.Folded
}

// A flagColor is a flag a market on the watchlist can wear, as
// TradingView's: a click on a row's left edge puts the red one on.
type flagColor struct {
	key, label string
	color      ui.Color
}

var flagColors = []flagColor{
	{"red", "红旗", ui.Hex("#f23645")}, {"blue", "蓝旗", ui.Hex("#2962ff")}, {"green", "绿旗", ui.Hex("#089981")},
	{"orange", "橙旗", ui.Hex("#ff9800")}, {"purple", "紫旗", ui.Hex("#9c27b0")},
}

func flagColorOf(key string) (flagColor, bool) {
	i := slices.IndexFunc(flagColors, func(f flagColor) bool { return f.key == key })
	if i < 0 {
		return flagColor{}, false
	}
	return flagColors[i], true
}

// setFlag puts the flag key on sym, "" taking it off.
func (a *application) setFlag(sym, key string) {
	flags := maps.Clone(a.set.Flags)
	if flags == nil {
		flags = map[string]string{}
	}
	if key == "" {
		delete(flags, sym)
	} else {
		flags[sym] = key
	}
	if len(flags) == 0 {
		flags = nil
	}
	a.set.Flags = flags
	a.save()
}

// flagShown is whether sym shows with the flag filter as chosen: "" all,
// "any" those with a flag, else those with that one.
func (a *application) flagShown(sym string) bool {
	switch f := a.set.Flags[sym]; a.set.FlagFilter {
	case "":
		return true
	case "any":
		return f != ""
	default:
		return f == a.set.FlagFilter
	}
}

// A watchRow is a row of the watchlist: a section's heading, with the number
// of its markets, or a market.
type watchRow struct {
	sec watchSection
	sym string // "" for the heading
	n   int
}

// watchRows are the watchlist's rows: each section with markets, its heading
// and, unless folded, its markets in the order of the watchlist, those the
// flag filter passes. A section of the user's own shows empty too, to drop
// markets in, unless the filter is on.
func (a *application) watchRows() []watchRow {
	var rows []watchRow
	folded := *a.foldedList()
	add := func(s watchSection, syms []string, keepEmpty bool) {
		syms = slices.DeleteFunc(syms, func(w string) bool { return !a.flagShown(w) })
		if len(syms) == 0 && (!keepEmpty || a.set.FlagFilter != "") {
			return
		}
		a.sortWatch(syms)
		rows = append(rows, watchRow{sec: s, n: len(syms)})
		if slices.Contains(folded, s.key) {
			return
		}
		for _, w := range syms {
			rows = append(rows, watchRow{sec: s, sym: w})
		}
	}
	if d := a.deck(); d != nil {
		for _, g := range d.Groups {
			add(watchSection{g.Name, g.Name}, slices.Clone(g.Symbols), true)
		}
		return rows
	}
	for _, s := range a.sectionOrder() {
		var syms []string
		for _, w := range a.set.Watch {
			if sectionOf(w) == s.key {
				syms = append(syms, w)
			}
		}
		add(s, syms, false)
	}
	return rows
}

// sortWatch sorts a section's markets as a click on a column's name chose,
// those without the number last either way; unsorted, they stay as dragged.
func (a *application) sortWatch(syms []string) {
	s := a.set.WatchSort
	if s.Col == "" {
		return
	}
	value := func(sym string) (float64, bool) {
		q, ok := a.quotes[sym]
		if !ok {
			return 0, false
		}
		chg, moved := a.change(sym, q)
		switch s.Col {
		case "last":
			return q.Last, true
		case "chg":
			return q.Last - q.Last/(1+chg), moved
		case "vol":
			return q.QuoteVolume, q.QuoteVolume > 0
		}
		return chg, moved
	}
	slices.SortStableFunc(syms, func(x, y string) int {
		var r int
		if s.Col == "sym" {
			bx, _ := a.names(x)
			by, _ := a.names(y)
			r = strings.Compare(bx, by)
		} else {
			vx, okx := value(x)
			vy, oky := value(y)
			if okx != oky { // the unknown last, whichever way
				if okx {
					return -1
				}
				return 1
			}
			r = cmp.Compare(vx, vy)
		}
		if s.Desc {
			return -r
		}
		return r
	})
}

// moveWatch moves the market of row from to before row to (len(rows) for
// the end), keeping it in its section: dropped above it, it goes to the top,
// below it to the bottom. The other sections' markets stay as they are. In
// a list of the user's own it goes into the section it drops in.
func (a *application) moveWatch(rows []watchRow, from, to int) {
	if d := a.deck(); d != nil {
		to = min(to, len(rows))
		a.moveTo(rows[from].sym, rows[max(to-1, 0)].sec.key, rows[:to])
		return
	}
	sym, key := rows[from].sym, rows[from].sec.key
	at := 0 // the section's other markets above where it drops
	for _, r := range rows[:min(to, len(rows))] {
		if r.sec.key == key && r.sym != "" && r.sym != sym {
			at++
		}
	}
	var mine []string
	for _, w := range a.set.Watch {
		if sectionOf(w) == key && w != sym {
			mine = append(mine, w)
		}
	}
	mine = slices.Insert(mine, at, sym)
	watch, j := slices.Clone(a.set.Watch), 0
	for i, w := range watch {
		if sectionOf(w) == key {
			watch[i], j = mine[j], j+1
		}
	}
	a.set.Watch = watch
	a.save()
}

// moveTo moves sym, in the user's own list, into its section group, after
// the section's markets among above (all of them for nil).
func (a *application) moveTo(sym, group string, above []watchRow) {
	d := a.deck()
	groups := cloneGroups(d.Groups)
	g := slices.IndexFunc(groups, func(g watchGroup) bool { return g.Name == group })
	if g < 0 {
		return
	}
	at := 0
	for _, r := range above {
		if r.sec.key == group && r.sym != "" && r.sym != sym {
			at++
		}
	}
	if above == nil {
		at = len(groups[g].Symbols)
	}
	for i := range groups {
		groups[i].Symbols = slices.DeleteFunc(groups[i].Symbols, func(s string) bool { return s == sym })
	}
	groups[g].Symbols = slices.Insert(groups[g].Symbols, min(at, len(groups[g].Symbols)), sym)
	d.Groups = groups
	a.save()
}

// moveSection puts the section key where the section to is: after it,
// dragged from above, before it from below.
func (a *application) moveSection(key, to string) {
	if d := a.deck(); d != nil {
		name := func(n string) func(watchGroup) bool { return func(g watchGroup) bool { return g.Name == n } }
		from, at := slices.IndexFunc(d.Groups, name(key)), slices.IndexFunc(d.Groups, name(to))
		if from < 0 || at < 0 || from == at {
			return
		}
		g := d.Groups[from]
		d.Groups = slices.Insert(slices.Delete(cloneGroups(d.Groups), from, from+1), at, g)
		a.save()
		return
	}
	var order []string
	for _, s := range a.sectionOrder() {
		order = append(order, s.key)
	}
	from, at := slices.Index(order, key), slices.Index(order, to)
	if from < 0 || at < 0 || from == at {
		return
	}
	order = slices.Insert(slices.Delete(order, from, from+1), at, key)
	a.set.Sections = order
	a.save()
}

// fold folds the section key away, or opens it.
func (a *application) fold(key string) {
	f := a.foldedList()
	if i := slices.Index(*f, key); i >= 0 {
		*f = slices.Delete(slices.Clone(*f), i, i+1)
	} else {
		*f = append(slices.Clone(*f), key)
	}
	a.save()
}

// showDeck shows the user's list name, "" for the one by market.
func (a *application) showDeck(name string) {
	a.set.ActiveDeck = name
	a.save()
	a.watchQuotes()
}

// uniqueName is name, or with a number after it when names has it.
func uniqueName(name string, names []string) string {
	out := name
	for i := 2; slices.Contains(names, out); i++ {
		out = fmt.Sprintf("%s %d", name, i)
	}
	return out
}

func (a *application) deckNames() (out []string) {
	for _, d := range a.set.WatchDecks {
		out = append(out, d.Name)
	}
	return out
}

func (a *application) groupNames() (out []string) {
	for _, g := range a.deck().Groups {
		out = append(out, g.Name)
	}
	return out
}

// addDeck keeps a list named name, with groups, and shows it.
func (a *application) addDeck(name string, groups []watchGroup, folded []string) {
	name = uniqueName(name, a.deckNames())
	a.set.WatchDecks = append(slices.Clone(a.set.WatchDecks), watchDeck{Name: name, Groups: groups, Folded: folded})
	a.showDeck(name)
}

// copyDeck keeps the list shown as a list of the user's own, its sections
// named as they read, for regrouping and renaming.
func (a *application) copyDeck() {
	if d := a.deck(); d != nil {
		a.addDeck(d.Name, cloneGroups(d.Groups), slices.Clone(d.Folded))
		return
	}
	var groups []watchGroup
	var folded []string
	for _, s := range a.sectionOrder() {
		var syms []string
		for _, w := range a.set.Watch {
			if sectionOf(w) == s.key {
				syms = append(syms, w)
			}
		}
		if len(syms) == 0 {
			continue
		}
		name := lang.T(s.label)
		groups = append(groups, watchGroup{Name: name, Symbols: syms})
		if slices.Contains(a.set.Folded, s.key) {
			folded = append(folded, name)
		}
	}
	a.addDeck(lang.T("我的自选"), groups, folded)
}

func (a *application) deleteDeck(name string) {
	a.set.WatchDecks = slices.DeleteFunc(slices.Clone(a.set.WatchDecks), func(d watchDeck) bool { return d.Name == name })
	if a.set.ActiveDeck == name {
		a.set.ActiveDeck = ""
	}
	a.save()
	a.watchQuotes()
}

// deleteGroup takes the section name out of the list shown, its markets
// going to the section above it, or below it for the first.
func (a *application) deleteGroup(name string) {
	d := a.deck()
	i := slices.IndexFunc(d.Groups, func(g watchGroup) bool { return g.Name == name })
	if i < 0 || len(d.Groups) < 2 {
		return
	}
	groups := cloneGroups(d.Groups)
	to := max(i-1, 0)
	if i == 0 {
		to = 1
	}
	for _, s := range groups[i].Symbols {
		if !slices.Contains(groups[to].Symbols, s) {
			groups[to].Symbols = append(groups[to].Symbols, s)
		}
	}
	d.Groups = slices.Delete(groups, i, i+1)
	d.Folded = slices.DeleteFunc(slices.Clone(d.Folded), func(f string) bool { return f == name })
	a.save()
}

// A naming is a name being typed in the bar over the watchlist: what for,
// a key of namings, and the name it replaces.
type naming struct {
	what, old, text string
	focus           bool
}

// namings are what a name is typed for, with the words asking for it.
var namings = map[string]string{
	"deck":         "新列表的名称",
	"deck-rename":  "列表的新名称",
	"group":        "新分区的名称",
	"group-rename": "分区的新名称",
}

func (a *application) startNaming(what, old string) {
	a.naming = naming{what: what, old: old, text: old, focus: true}
}

// commitName does what the name was typed for; an empty one does nothing.
// A name the list has already gets a number after it.
func (a *application) commitName() {
	n := a.naming
	a.naming = naming{}
	name := strings.TrimSpace(n.text)
	if name == "" || name == n.old {
		return
	}
	d := a.deck()
	if n.what == "deck" {
		a.addDeck(name, []watchGroup{{Name: lang.T("自选")}}, nil)
		return
	}
	if d == nil {
		return
	}
	switch n.what {
	case "deck-rename":
		d.Name = uniqueName(name, a.deckNames())
		a.set.ActiveDeck = d.Name
	case "group":
		d.Groups = append(cloneGroups(d.Groups), watchGroup{Name: uniqueName(name, a.groupNames())})
	case "group-rename":
		i := slices.IndexFunc(d.Groups, func(g watchGroup) bool { return g.Name == n.old })
		if i < 0 {
			return
		}
		name = uniqueName(name, a.groupNames())
		d.Groups = cloneGroups(d.Groups)
		d.Groups[i].Name = name
		if j := slices.Index(d.Folded, n.old); j >= 0 {
			d.Folded = slices.Clone(d.Folded)
			d.Folded[j] = name
		}
	}
	a.save()
}

// stepWatch shows on the chart the market by rows down the watchlist as it
// shows, around from the bottom to the top: -1 for the one above.
func (a *application) stepWatch(by int) {
	var syms []string
	for _, r := range a.watchRows() {
		if r.sym != "" {
			syms = append(syms, r.sym)
		}
	}
	if len(syms) == 0 {
		return
	}
	i := slices.Index(syms, a.symbol)
	switch {
	case i < 0 && by > 0:
		i = 0
	case i < 0:
		i = len(syms) - 1
	default:
		i = (i + by + len(syms)) % len(syms)
	}
	a.reveal = syms[i]
	a.openSynced(syms[i], a.interval)
}

// sectionDrag is a section's heading being dragged to another place.
type sectionDrag struct{ key string }

var chevronIcon = svg("<path d='m6 3.5 4.5 4.5-4.5 4.5'/>")

// watchlistRows shows the watchlist in its sections, the markets of each
// in cols columns, a heading across them; in one column a market is
// dragged to another place in its section.
func (a *application) watchlistRows(c *ui.Context, t *ui.Theme, k palette, cols int, nums []shownCol) {
	rows := a.watchRows()
	if len(rows) == 0 {
		empty := "在上面搜索币、期货或美股，点一下就会加进来"
		if a.set.FlagFilter != "" {
			empty = "没有带这种旗标的品种：右键一行，或点它左边，给它加上旗标"
		}
		ui.Text(c, lang.T(empty)).FontSize(12).TextColor(t.TextMuted).Padding(12)
		return
	}
	l := &a.watchList
	l.Header = func(i int) bool { return i < len(rows) && rows[i].sym == "" }
	l.Key = func(i int) any {
		if i < len(rows) {
			return rows[i].sec.key + "|" + rows[i].sym
		}
		return i
	}
	l.Reorder = func(from []int, to int) {
		if len(from) == 1 && from[0] < len(rows) && rows[from[0]].sym != "" {
			a.moveWatch(rows, from[0], to)
		}
	}
	if a.set.WatchSort.Col != "" || a.set.FlagFilter != "" { // sorted, a drag would move a row it puts back; filtered, among rows hidden
		l.Reorder = nil
	}
	var open, remove, folding string
	var moved [2]string
	row := func(i int) {
		r := rows[i]
		if r.sym == "" {
			if f, m := a.sectionHeading(c, t, k, r); f {
				folding = r.sec.key
			} else if m != "" {
				moved = [2]string{m, r.sec.key}
			}
			return
		}
		q, ok := a.quotes[r.sym]
		switch opened, removed := a.quoteRow(c, t, k, r.sym, q, ok, rowWatched, nums); {
		case removed:
			remove = r.sym
		case opened && r.sym != a.symbol:
			open = r.sym
		}
	}
	// Delete or Backspace, the list having the focus, takes the chart's
	// market off it: the row a click or the arrows chose.
	unwatch := func(e ui.Element) {
		e.TabStop(false) // a click on a row gives it the focus, Tab passing over it
		for _, key := range []ui.Key{ui.KeyDelete, ui.KeyBackspace} {
			e.OnShortcut(0, key, func() {
				if a.watched(a.symbol) {
					a.unwatch(a.symbol)
				}
			})
		}
	}
	if cols > 1 {
		grid := ui.Scroll(c.Key("watch-grid")).Grow(1).FillWidth().MinHeight(0)
		unwatch(grid)
		grid.Children(func() {
			ui.Grid(c).Columns(cols).GapX(16).FillWidth().Padding(0, 8, 8, 0).Children(func() {
				for i, r := range rows {
					if r.sym == "" {
						ui.Box(c.Key("watch-heading-" + r.sec.key)).ColumnSpan(-1).Children(func() { row(i) })
					} else {
						row(i)
					}
				}
			})
		})
	} else {
		unwatch(ui.List(c.Key("watch"), l, len(rows), row).Grow(1).FillWidth().MinHeight(0))
	}
	switch {
	case remove != "":
		a.unwatch(remove)
	case open != "":
		a.open(open, a.interval)
	case folding != "":
		a.fold(folding)
	case moved[0] != "":
		a.moveSection(moved[0], moved[1])
	}
}

// sectionHeading is a section's heading: its name and number of markets,
// folding it at a click and taking another heading dropped on it. It
// reports a click, and the section dropped on it.
func (a *application) sectionHeading(c *ui.Context, t *ui.Theme, k palette, r watchRow) (clicked bool, dropped string) {
	folded := slices.Contains(*a.foldedList(), r.sec.key)
	h := ui.Row(c.Key("sec-"+r.sec.key)).FillWidth().Height(28).Shrink(0).Padding(0, 12, 0, 10).Gap(6).AlignItems(ui.Center).
		Background(k.bg).Cursor(ui.CursorPointer).Label(lang.T(r.sec.label)).Drag(sectionDrag{r.sec.key})
	if over, ok := ui.DragOver[sectionDrag](h); ok && over.key != r.sec.key {
		h.Background(k.chosen)
	} else if h.Hovered() {
		h.Background(k.hover)
	}
	if got, ok := ui.Drop[sectionDrag](h); ok && got.key != r.sec.key {
		dropped = got.key
	}
	if d := a.deck(); d != nil { // the user's own section: renamed and deleted here
		name, last := r.sec.key, len(d.Groups) < 2
		h.ContextMenu(func(m *ui.Menu) {
			if m.Item(lang.T("重命名分区…")).Chosen() {
				a.later = append(a.later, func() { a.startNaming("group-rename", name) })
			}
			if m.Item(lang.T("删除分区")).Tooltip(lang.T("它的品种归到上一个分区")).Disabled(last).Chosen() {
				a.later = append(a.later, func() { a.deleteGroup(name) })
			}
		})
	}
	tip := lang.T("点一下收起，拖动标题可以调换分区的顺序")
	if folded {
		tip = lang.T("点一下展开，拖动标题可以调换分区的顺序")
	}
	h.Tooltip(tip).Children(func() {
		angle := float32(90)
		if folded {
			angle = 0
		}
		ui.Icon(c, chevronIcon).Size(12, 12).Shrink(0).TextColor(t.TextMuted).Rotate(angle)
		ui.Text(c, lang.T(r.sec.label)).FontSize(12).FontWeight(600).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, strconv.Itoa(r.n)).FontSize(11.5).FontFeatures("tnum").TextColor(k.muted).SingleLine()
	})
	return h.Clicked(), dropped
}

var (
	// flagIcon is TradingView's flag on a row's left edge: a ribbon with a notch.
	flagIcon    = ui.MustParseSVG([]byte("<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 14'><path d='M0 0h10L7 7l3 7H0z' fill='currentColor'/></svg>"))
	flagLine    = svg("<path d='M4 14V2.5M4 2.5h8l-2 3.25 2 3.25H4'/>")
	moreChevron = svg("<path d='m4.5 6 3.5 3.5L11.5 6'/>")
)

const watchBarH = 32

// watchBar heads the watchlist, as TradingView's: the list shown, switched
// in its menu, where lists of the user's own are made, copied, renamed and
// deleted; the flag filter; and in a list of the user's own, a button that
// adds a section. Under it, a name being typed for one of those.
func (a *application) watchBar(c *ui.Context, t *ui.Theme, k palette) {
	d := a.deck()
	ui.Row(c.Key("watch-bar")).FillWidth().Height(watchBarH).Shrink(0).Padding(0, 6).Gap(2).AlignItems(ui.Center).Children(func() {
		name := lang.T("默认自选")
		if d != nil {
			name = d.Name
		}
		b := ui.ButtonBase(c.Key("deck-menu")).Height(28).MinWidth(0).Shrink(1).PaddingX(8).Radius(4).Cursor(ui.CursorPointer).
			Label(lang.T("切换自选列表")).Tooltip(lang.T("切换自选列表，或新建自己分区的列表"))
		if b.Hovered() {
			b.Background(k.hover)
		}
		b.Children(func() {
			ui.Row(c).FillHeight().Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(k.text).SingleLine().Shrink(1).MinWidth(0)
				ui.Icon(c, moreChevron).Size(12, 12).Shrink(0).TextColor(t.TextMuted)
			})
		})
		b.PopoverMenuButton(a.deckMenu)
		a.flagFilterButton(c, t, k)
		ui.Box(c).Grow(1)
		if d != nil && legendButton(c, t, k, "add-group", "添加分区", plusIcon).Clicked() {
			a.startNaming("group", "")
		}
	})
	if a.naming.what == "" {
		return
	}
	ui.Row(c.Key("naming")).FillWidth().Shrink(0).Padding(4, 12, 2, 12).Gap(6).AlignItems(ui.Center).Children(func() {
		ask := lang.T(namings[a.naming.what])
		in := ui.TextInput(c.Key("naming-"+a.naming.what), &a.naming.text).Grow(1).MinWidth(0).Height(30).FontSize(13).
			Background(k.field).Placeholder(ask).Label(ask)
		if a.naming.focus {
			in.Focus()
			a.naming.focus = false
		}
		ok := ui.Button(c, lang.T("确定")).Clicked()
		if in.Submitted() || ok {
			a.later = append(a.later, a.commitName)
		}
		if ui.Button(c, lang.T("取消")).Clicked() {
			a.naming = naming{}
		}
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.naming = naming{} })
}

// deckMenu switches the list shown and makes, copies, renames and deletes
// lists of the user's own.
func (a *application) deckMenu(m *ui.Menu) {
	do := func(f func()) { a.later = append(a.later, f) }
	if m.Item(lang.T("默认自选")).Subtitle(lang.T("按市场自动分区")).Radio(a.deck() == nil).Chosen() {
		do(func() { a.showDeck("") })
	}
	for _, d := range a.set.WatchDecks {
		name := d.Name
		if m.Item(name).Radio(a.set.ActiveDeck == name).Chosen() {
			do(func() { a.showDeck(name) })
		}
	}
	m.Separator()
	if m.Item(lang.T("新建自定义列表…")).Chosen() {
		do(func() { a.startNaming("deck", "") })
	}
	if m.Item(lang.T("复制当前为自定义列表")).Tooltip(lang.T("分区可以改名、增删，品种可以拖到任意分区")).Chosen() {
		do(a.copyDeck)
	}
	if d := a.deck(); d != nil {
		name := d.Name
		m.Separator()
		if m.Item(lang.T("添加分区…")).Chosen() {
			do(func() { a.startNaming("group", "") })
		}
		if m.Item(lang.T("重命名列表…")).Chosen() {
			do(func() { a.startNaming("deck-rename", name) })
		}
		if m.Item(lang.F("删除列表「%s」", name)).Danger().Chosen() {
			do(func() { a.deleteDeck(name) })
		}
	}
}

// flagFilterButton shows the watchlist's markets with a flag only, or with
// one color of flag, as chosen in its menu.
func (a *application) flagFilterButton(c *ui.Context, t *ui.Theme, k palette) {
	col := t.TextMuted
	switch f, ok := flagColorOf(a.set.FlagFilter); {
	case ok:
		col = f.color
	case a.set.FlagFilter == "any":
		col = k.text
	}
	label := lang.T("按旗标筛选")
	b := ui.ButtonBase(c.Key("flag-filter")).Size(28, 28).Shrink(0).Center().Radius(4).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	switch {
	case a.set.FlagFilter != "":
		b.Background(k.chosen)
	case b.Hovered():
		b.Background(k.hover)
	}
	b.Children(func() { ui.Icon(c, flagLine).Size(16, 16).TextColor(col) })
	b.PopoverMenuButton(func(m *ui.Menu) {
		pick := func(label, key string) {
			if m.Item(lang.T(label)).Radio(a.set.FlagFilter == key).Chosen() {
				a.later = append(a.later, func() { a.set.FlagFilter = key; a.save() })
			}
		}
		pick("显示全部", "")
		pick("所有带旗标的", "any")
		m.Separator()
		for _, f := range flagColors {
			pick(f.label, f.key)
		}
	})
}

// rowMenu is a watchlist row's right-click menu: its flag, the section it
// is in, in a list of the user's own, and taking it off.
func (a *application) rowMenu(m *ui.Menu, sym string) {
	do := func(f func()) { a.later = append(a.later, f) }
	now := a.set.Flags[sym]
	for _, f := range flagColors {
		key := f.key
		if now == key {
			key = ""
		}
		if m.Item(lang.T(f.label)).Checked(now == f.key).Chosen() {
			do(func() { a.setFlag(sym, key) })
		}
	}
	if m.Item(lang.T("清除旗标")).Disabled(now == "").Chosen() {
		do(func() { a.setFlag(sym, "") })
	}
	if d := a.deck(); d != nil && len(d.Groups) > 1 {
		m.Separator()
		m.Submenu(lang.T("移到分区"), func(m *ui.Menu) {
			for _, g := range d.Groups {
				name, in := g.Name, slices.Contains(g.Symbols, sym)
				if m.Item(lang.T(name)).Checked(in).Disabled(in).Chosen() {
					do(func() { a.moveTo(sym, name, nil) })
				}
			}
		})
	}
	m.Separator()
	if m.Item(lang.T("移出自选")).Chosen() {
		do(func() { a.unwatch(sym) })
	}
}

// watchDetail, under the watchlist, is the chart's market, as TradingView's:
// its name and where it trades, its last price and move, whether its prices
// come live, and what else came in about it. Its top edge drags it higher or
// lower; its button folds it to its first line, and opens it again.
func (a *application) watchDetail(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	_, wh := c.Size()
	room := wh - topChrome - 48 - watchBarH - 28 - 120 // the search, the lists' bar, the columns' names and a few rows above it
	h, least := min(float32(st.WatchDetailH), room), float32(detailMinH)
	if !st.WatchDetail {
		h, least = 44, 44
	}
	if h < least || room < least {
		return
	}
	base, quote := a.names(a.symbol)
	ui.Column(c.Key("watch-detail")).FillWidth().Height(h).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(k.line).ClipY().Children(func() {
		ui.Row(c).FillWidth().Height(44).Shrink(0).Padding(0, 8, 0, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			a.symIcon(c, a.symbol, 26)
			ui.RichText(c, ui.Span{Text: base, Size: 16, Weight: 700, Color: k.text}, ui.Span{Text: suffix(quote), Size: 13, Color: t.TextMuted}).
				SingleLine().Shrink(1).MinWidth(0)
			ui.Box(c).Grow(1)
			label, angle := "收起商品详情", float32(90)
			if !st.WatchDetail {
				label, angle = "展开商品详情", -90
			}
			b := ui.ButtonBase(c.Key("detail-fold")).Size(26, 26).Shrink(0).Center().Radius(4).Cursor(ui.CursorPointer).
				Label(lang.T(label)).Tooltip(lang.T(label))
			if b.Hovered() {
				b.Background(k.hover)
			}
			if b.Children(func() { ui.Icon(c, chevronIcon).Size(12, 12).TextColor(t.TextMuted).Rotate(angle) }).Clicked() {
				st.WatchDetail = !st.WatchDetail
				a.save()
			}
		})
		if !st.WatchDetail {
			return
		}
		// Below the name, what does not fit the height dragged scrolls.
		ui.Scroll(c.Key("watch-detail-body")).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				ui.Text(c, a.describe(a.symbol)).FontSize(12).TextColor(t.TextMuted).SingleLine().FillWidth().Padding(0, 14)
				last, from, _, ok, moved := a.lastPrice()
				ui.Row(c).FillWidth().Padding(6, 14, 0, 14).Gap(6).AlignItems(ui.End).Children(func() {
					if !ok {
						ui.Text(c, "—").FontSize(26).FontWeight(700).TextColor(t.TextMuted)
						return
					}
					ui.Text(c, a.commaPrice(a.symbol, last)).FontSize(26).FontWeight(700).FontFeatures("tnum").TextColor(k.text).SingleLine().Shrink(0)
					if quote != "" {
						ui.Text(c, quote).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(0).Margin(0, 0, 5, 0)
					}
					if moved && from > 0 { // counted from the price shown, the bar's or the quote's
						chg := last/from - 1
						ui.Text(c, a.signedPrice(a.symbol, last-from)+"  "+fmt.Sprintf("%+.2f%%", chg*100)).FontSize(13.5).FontWeight(600).
							FontFeatures("tnum").TextColor(k.move(chg)).SingleLine().Shrink(0).Margin(0, 0, 4, 4)
					}
				})
				a.extDetail(c, t, k)
				text, col := a.streamState(t, k)
				ui.Row(c).Padding(4, 14, 0, 14).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(3.5).Background(col)
					ui.Text(c, text).FontSize(12).TextColor(col).SingleLine()
				})
				if stats := a.detailStats(from, moved); len(stats) > 0 {
					ui.Grid(c).Columns(2).GapX(16).GapY(8).FillWidth().Padding(12, 14, 12, 14).Children(func() {
						for _, s := range stats {
							ui.Column(c).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, s[0]).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
								ui.Text(c, s[1]).FontSize(13).FontWeight(500).FontFeatures("tnum").TextColor(k.text).SingleLine()
							})
						}
					})
				}
			})
		})
		// Last, over what it covers: the top edge, dragged.
		grip := ui.Box(c.Key("detail-grip")).Absolute().Left(0).Right(0).Top(0).Height(5).Cursor(ui.CursorResizeRow).
			Label(lang.T("拖动调整商品详情的高度"))
		if grip.Hovered() || grip.Dragging() {
			grip.Children(func() { ui.Box(c).FillWidth().Height(3).Background(k.accent.Alpha(0.6)) })
		}
		if _, dy, ok := grip.Dragged(); ok && dy != 0 {
			st.WatchDetailH = float64(min(max(h-dy, detailMinH), min(detailMaxH, room)))
			c.Invalidate()
		}
		if _, _, ended := grip.DragEnded(); ended {
			a.save()
		}
	})
}

// describe is what a market is and where it trades, under its name in the
// detail: ETH/USDT · 币安永续, 纳指 E-mini · CME · 晚 10 分钟.
func (a *application) describe(sym string) string {
	what := strings.TrimSpace(a.after(sym))
	if !market.IsListed(sym) {
		base, quote := a.names(sym)
		what = base + suffix(quote)
	}
	return strings.TrimPrefix(what+" · "+venue(sym), " · ")
}

// detailStats are, as names and values, what came in about the chart's
// market besides its price: a perpetual's mark price and funding, the price
// its move counts from, the 24 hours' turnover and the newest bar's volume.
// What has not come is left out, never made up.
func (a *application) detailStats(from float64, moved bool) (out [][2]string) {
	sym := a.symbol
	if market.IsPerp(sym) && a.fundingOf == sym {
		out = append(out, [2]string{lang.T("标记价格"), a.commaPrice(sym, a.funding.Mark)},
			[2]string{lang.T("资金费率"), fmt.Sprintf("%+.4f%%", a.funding.Rate*100)})
	}
	if moved && from > 0 {
		name := "今日开盘"
		if market.IsListed(sym) {
			name = "昨收"
		}
		out = append(out, [2]string{lang.T(name), a.commaPrice(sym, from)})
	}
	if q, ok := a.quotes[sym]; ok && !market.IsListed(sym) && q.QuoteVolume > 0 {
		_, quote := a.names(sym)
		out = append(out, [2]string{lang.T("24 小时成交额"), strings.TrimSpace(formatVolume(q.QuoteVolume) + " " + quote)})
	}
	if bars := a.live(); len(bars) > 0 && hasVolume(sym) && bars[len(bars)-1].V > 0 { // the market's now, in a replay too
		iv, _ := intervalOf(a.interval)
		out = append(out, [2]string{lang.F("%s成交量", iv.name()), strings.TrimSpace(formatVolume(bars[len(bars)-1].V) + " " + a.volumeUnit(sym))})
	}
	return out[:min(len(out), 4)]
}
