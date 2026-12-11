package main

import (
	"testing"

	"candle/market"
)

// biquote's markets come from its feed, and the search finds them by their
// names, in a section of their own.
func TestBiquoteMarkets(t *testing.T) {
	a := testApp()
	a.bqList = []market.Instrument{
		{ID: "BQ:XAUUSD", Code: "XAUUSD", Name: "Gold vs US Dollar", Tick: 0.01},
		{ID: "BQ:EURUSD", Code: "EURUSD", Name: "Euro vs US Dollar", Tick: 0.00001},
	}
	a.searchGen++
	if _, ok := a.feedOf("BQ:XAUUSD").(market.Biquote); !ok {
		t.Fatalf("the gold comes from %T", a.feedOf("BQ:XAUUSD"))
	}
	if _, ok := a.feedOf("XAUUSDT.P").(market.Perp); !ok {
		t.Fatalf("a perpetual comes from %T", a.feedOf("XAUUSDT.P"))
	}
	if got := sectionOf("BQ:XAUUSD"); got != "bq" {
		t.Fatalf("the section is %q", got)
	}
	if tag := exchangeTag("BQ:XAUUSD"); tag != "biquote" {
		t.Fatalf("the tag is %q", tag)
	}
	hits := a.findings("XAUUSD", 5)
	if len(hits) == 0 || hits[0].Symbol != "BQ:XAUUSD" {
		t.Fatalf("%+v", hits)
	}
	if hits := a.findings("gold", 5); len(hits) == 0 || hits[0].Symbol != "BQ:XAUUSD" {
		t.Fatalf("gold found %+v", hits) // by its description
	}
	groups := byFeed([]string{"BQ:XAUUSD", "BTCUSDT", "BQ:EURUSD"})
	if len(groups) != 2 || len(groups[1]) != 2 {
		t.Fatalf("%v", groups)
	}
}

// The exchange filter reads biquote's prefix before the crypto exchanges', or
// the exchange that has no prefix of its own would claim its markets.
func TestBiquoteExchangeFilter(t *testing.T) {
	for sym, want := range map[string]string{
		"BQ:XAUUSD":     "BQ",
		"BYBIT:BTCUSDT": "Bybit",
		"MEXC:BTCUSDT":  "MEXC",
		"BTCUSDT":       "Binance",
	} {
		if got := symbolExchange(sym); got != want {
			t.Fatalf("%s is on %q, want %q", sym, got, want)
		}
	}
}
