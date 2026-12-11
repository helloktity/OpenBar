package main

import (
	"testing"
	"time"

	"candle/market"
)

// biquoteApp is the app with biquote answering, as the fake server says.
func biquoteApp(t *testing.T) (*application, chan func()) {
	t.Helper()
	srv := biquoteFake(t)
	t.Cleanup(srv.Close)
	a := testApp()
	a.bq = market.Biquote{HTTP: srv.Client(), Base: srv.URL, Every: 50 * time.Millisecond}
	queue := make(chan func(), 100)
	a.spawn = func(f func()) { go f() }
	a.post = func(f func()) { queue <- f }
	return a, queue
}

// The watchlist shows biquote's markets' prices and the day's move.
func TestBiquoteWatchlistQuotes(t *testing.T) {
	a, queue := biquoteApp(t)
	defer func() {
		if a.stopWatch != nil {
			a.stopWatch()
		}
	}()
	a.set.Watch = []string{"BQ:XAUUSD"}
	a.watchQuotes()
	tt := newTester(a, true)
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		tt.Frame()
		select {
		case f := <-queue:
			f()
		default:
		}
		time.Sleep(5 * time.Millisecond)
	}
	q, ok := a.quotes["BQ:XAUUSD"]
	if !ok || q.Last == 0 {
		t.Fatalf("no gold quote: %+v", a.quotes)
	}
	chg, ok := a.change("BQ:XAUUSD", q)
	if !ok || chg < 0.005 || chg > 0.015 {
		t.Fatalf("the day's move is %v, %v", chg, ok)
	}
}

// The search shows biquote's markets' prices before they are watched.
func TestBiquoteSearchQuotes(t *testing.T) {
	a, queue := biquoteApp(t)
	defer func() {
		if a.stopWatch != nil {
			a.stopWatch()
		}
	}()
	a.query = "gold"
	a.priceHits("gold", []market.Ticker{{Symbol: "BQ:XAUUSD"}})
	tt := newTester(a, true)
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		tt.Frame()
		select {
		case f := <-queue:
			f()
		default:
		}
		time.Sleep(5 * time.Millisecond)
	}
	if q, ok := a.quotes["BQ:XAUUSD"]; !ok || q.Last == 0 {
		t.Fatalf("the hits have no prices: %+v", a.quotes)
	}
}

// A biquote market's search row shows its price and move, not the zeros its
// own list of markets carries: that has no prices.
func TestBiquoteSearchRow(t *testing.T) {
	a := testApp()
	a.set.Watch = []string{"BTCUSDT"}
	a.bqList = []market.Instrument{{ID: "BQ:XAUUSD", Code: "XAUUSD", Name: "Gold vs US Dollar", Tick: 0.01}}
	a.bqByID = map[string]int{"BQ:XAUUSD": 0}
	a.quotes["BQ:XAUUSD"] = market.Ticker{Symbol: "BQ:XAUUSD", Open: 3614.06, Last: 3650.2}
	tt := newTester(a, true)
	a.query = "XAUUSD"
	tt.Frame()
	if !tt.HasText("3,650.20") || !tt.HasText("+36.14") || !tt.HasText("+1.00%") {
		t.Fatalf("the row reads %q", tt.Texts())
	}
}
