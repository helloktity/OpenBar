package main

import (
	"slices"
	"testing"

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
