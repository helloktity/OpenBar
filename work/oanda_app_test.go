package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"candle/market"
)

// OANDA's markets come from its own feed, in a section of their own, and the
// search finds them by their code.
func TestOandaMarkets(t *testing.T) {
	a := testApp()
	a.oandaList = []market.Instrument{{ID: "OANDA:XAUUSD", Code: "XAUUSD", Name: "Gold/USD", Tick: 0.01}}
	a.oandaByID = map[string]int{"OANDA:XAUUSD": 0}
	a.oandaKinds = map[string]string{"OANDA:XAUUSD": "oanda_commodity"}
	if _, ok := a.feedOf("OANDA:XAUUSD").(market.Oanda); !ok {
		t.Fatal("not OANDA's feed")
	}
	if got := sectionOf("OANDA:XAUUSD"); got != "oanda" {
		t.Errorf("section %q", got)
	}
	if tag := exchangeTag("OANDA:XAUUSD"); tag != "OANDA" {
		t.Errorf("tag %q", tag)
	}
	if got := venue("OANDA:XAUUSD"); got != "OANDA" {
		t.Errorf("venue %q", got)
	}
	if got := a.tick("OANDA:XAUUSD"); got != 0.01 {
		t.Errorf("tick %v", got)
	}
	hits := searchAll("xauusd", nil, append(localMarkets, a.oandaList...), nil, nil, 10)
	if len(hits) != 1 || hits[0].Symbol != "OANDA:XAUUSD" {
		t.Fatalf("%+v", hits)
	}
	if groups := groupHits(hits, a.hitSections()); len(groups) != 1 || groups[0].sec.key != "oanda_commodity" {
		t.Fatalf("%+v", groups)
	}
	// Nothing typed still lists its markets, and OANDA is an exchange of the search.
	if !slices.ContainsFunc(a.browseHits(nil, nil), func(t market.Ticker) bool { return t.Symbol == "OANDA:XAUUSD" }) {
		t.Error("gold not among the markets shown with nothing typed")
	}
	if sectionLabel("oanda_forex") != "OANDA 外汇" || catOfSection("oanda_index") != "index" {
		t.Error("OANDA's sections are not the search's")
	}
	if got := byFeed([]string{"OANDA:XAUUSD"}); len(got) != 1 || len(got[0]) != 1 || got[0][0] != "OANDA:XAUUSD" {
		t.Fatalf("%v", got)
	}
}

// 确认 keeps the account the OANDA page was filled with, and 取消 puts the
// one before back.
func TestOandaSettings(t *testing.T) {
	a := testApp()
	a.oanda = market.Oanda{Token: "old"}
	a.openSettings()
	a.set.Oanda = oandaSettings{Token: "new", Account: "101-001", Live: true}
	a.applyOanda()
	if a.oanda.Token != "new" || a.oanda.Account != "101-001" || !a.oanda.Live {
		t.Fatalf("%+v", a.oanda)
	}
	a.openSettings()
	a.set.Oanda = oandaSettings{}
	a.closeSettings(false)
	if a.set.Oanda.Token != "new" || a.oanda.Token != "new" {
		t.Fatalf("取消 kept %+v, feed %+v", a.set.Oanda, a.oanda)
	}
}

// Switching accounts throws away a load still in flight: the old account's
// markets must not come back into the search under the new one.
func TestOandaSwitchDropsStaleLoad(t *testing.T) {
	a := testApp()
	a.set.Watch, a.tabs = nil, nil // no quote followers spawned by applyOanda
	var spawned, posted []func()
	a.spawn = func(f func()) { spawned = append(spawned, f) }
	a.post = func(f func()) { posted = append(posted, f) }

	calls := 0
	a.oandaFetch = func(context.Context) ([]byte, error) {
		calls++
		if calls == 1 {
			return []byte(`{"instruments":[{"name":"EUR_USD","type":"CURRENCY","displayName":"Euro / US Dollar","pipLocation":-4}]}`), nil
		}
		return []byte(`{"instruments":[{"name":"USD_JPY","type":"CURRENCY","displayName":"US Dollar / Japanese Yen","pipLocation":-2}]}`), nil
	}

	// The old account's load is out.
	a.oanda = market.Oanda{Token: "old-token", Account: "old-account"}
	a.loadOanda()
	if len(spawned) != 1 || !a.oandaLoading {
		t.Fatalf("old load not started: %d spawned, loading %v", len(spawned), a.oandaLoading)
	}

	// The user switches accounts before it answers.
	a.set.Oanda = oandaSettings{Token: "new-token", Account: "new-account"}
	a.applyOanda()
	if len(spawned) != 2 || !a.oandaLoading {
		t.Fatalf("new load not started: %d spawned, loading %v", len(spawned), a.oandaLoading)
	}

	// The old answer arrives last and must be thrown away.
	spawned[0]()
	for _, f := range posted {
		f()
	}
	posted = nil
	if !a.oandaLoading || a.oandaList != nil {
		t.Fatalf("stale load changed the app: loading %v, list %+v", a.oandaLoading, a.oandaList)
	}

	// The new account's answer lands.
	spawned[1]()
	for _, f := range posted {
		f()
	}
	if _, ok := a.oandaByID["OANDA:USDJPY"]; !ok || a.oandaLoading {
		t.Fatalf("new markets not loaded: loading %v, %+v", a.oandaLoading, a.oandaByID)
	}
	if _, ok := a.oandaByID["OANDA:EURUSD"]; ok {
		t.Fatal("the old account's market came back")
	}
}

// OANDA's search prices come in batches: one CSV rejected as a whole cannot
// hide every market's price, and no call asks for more than the batch size.
func TestOandaSearchQuotesBatched(t *testing.T) {
	prevBatch, prevDelay := oandaQuoteBatch, priceHitsDelay
	oandaQuoteBatch, priceHitsDelay = 2, 5*time.Millisecond
	t.Cleanup(func() { oandaQuoteBatch, priceHitsDelay = prevBatch, prevDelay })

	var mu sync.Mutex
	var batches [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		codes := strings.Split(r.URL.Query().Get("instruments"), ",")
		mu.Lock()
		batches = append(batches, codes)
		mu.Unlock()
		prices := make([]map[string]any, 0, len(codes))
		for _, code := range codes {
			prices = append(prices, map[string]any{
				"instrument": code,
				"bids":       []map[string]any{{"price": "1.1"}},
				"asks":       []map[string]any{{"price": "1.2"}},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"prices": prices})
	}))
	defer srv.Close()

	a := testApp()
	a.oanda = market.Oanda{HTTP: srv.Client(), Base: srv.URL, Token: "token", Account: "101-001"}
	queue := make(chan func(), 20)
	a.spawn = func(f func()) { go f() }
	a.post = func(f func()) { queue <- f }
	drain := func() {
		for {
			select {
			case f := <-queue:
				f()
			default:
				return
			}
		}
	}

	codes := []string{"EUR_USD", "GBP_USD", "AUD_USD", "USD_CAD", "USD_JPY"}
	hits := make([]market.Ticker, 0, len(codes))
	for _, code := range codes {
		hits = append(hits, market.Ticker{Symbol: market.OandaName(code)})
	}
	a.query, a.priced = "eur", map[string]time.Time{}
	a.priceHits("eur", hits)
	wantCalls := (len(codes) + oandaQuoteBatch - 1) / oandaQuoteBatch
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		drain()
		mu.Lock()
		n := len(batches)
		mu.Unlock()
		all := true
		for _, code := range codes {
			if _, ok := a.quotes[market.OandaName(code)]; !ok {
				all = false
			}
		}
		if n == wantCalls && all {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	drain()

	mu.Lock()
	got := slices.Clone(batches)
	mu.Unlock()
	if len(got) != wantCalls {
		t.Fatalf("got %d pricing calls, want %d: %v", len(got), wantCalls, got)
	}
	seen := map[string]bool{}
	for _, batch := range got {
		if len(batch) > oandaQuoteBatch {
			t.Fatalf("batch too large: %v", batch)
		}
		for _, code := range batch {
			seen[code] = true
		}
	}
	for _, code := range codes {
		if !seen[code] {
			t.Errorf("%s not asked for", code)
		}
		if q, ok := a.quotes[market.OandaName(code)]; !ok || q.Last != 1.15 {
			t.Errorf("%s quote: %+v, got %v", code, q, ok)
		}
	}
}

// OANDA's search prices carry no opening price: the row's move and 24h
// percent come from the market's first bar of the day.
func TestOandaSearchShowsMove(t *testing.T) {
	a := testApp()
	a.set.Watch, a.tabs = nil, nil
	day := a.dayStart(time.Now())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/candles") {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"candles":[{"time":%q,"volume":1,"complete":true,"mid":{"o":"100","h":"100","l":"100","c":"100"}}]}`,
			time.UnixMilli(day).UTC().Format(time.RFC3339Nano))
	}))
	defer srv.Close()
	a.oanda = market.Oanda{HTTP: srv.Client(), Base: srv.URL, Token: "token", Account: "ACC"}
	a.oandaList = []market.Instrument{{ID: "OANDA:XAUUSD", Code: "XAUUSD", Name: "Gold/USD", Tick: 0.01}}
	a.oandaByID = map[string]int{"OANDA:XAUUSD": 0}
	a.oandaKinds = map[string]string{"OANDA:XAUUSD": "oanda_commodity"}
	a.quotes["OANDA:XAUUSD"] = market.Ticker{Symbol: "OANDA:XAUUSD", Last: 110}

	queue := make(chan func(), 50)
	a.spawn = func(f func()) { go f() }
	a.post = func(f func()) { queue <- f }
	drain := func() {
		for {
			select {
			case f := <-queue:
				f()
			default:
				return
			}
		}
	}
	a.query = "XAUUSD"
	tt := newTester(a, true)
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		tt.Frame()
		drain()
		if o := a.dayOpens["OANDA:XAUUSD"]; o.price > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	drain()
	if o := a.dayOpens["OANDA:XAUUSD"]; o.price != 100 {
		t.Fatalf("the day's open was not asked: %+v", o)
	}
	if !tt.HasText("+10.00") || !tt.HasText("+10.00%") {
		t.Fatalf("the row reads %q", tt.Texts())
	}
}
