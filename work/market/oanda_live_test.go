package market

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

// OANDA's account, with CANDLE_LIVE=1 and OANDA_TOKEN and OANDA_ACCOUNT set:
// its bars, the markets it has and those it has not, its quotes, and gold's
// bars where its stream does not carry gold at all.
func TestOandaLive(t *testing.T) {
	tok, acct := os.Getenv("OANDA_TOKEN"), os.Getenv("OANDA_ACCOUNT")
	if os.Getenv("CANDLE_LIVE") == "" || tok == "" || acct == "" {
		t.Skip("needs CANDLE_LIVE=1, OANDA_TOKEN and OANDA_ACCOUNT")
	}
	// Through the system proxy, as the app's client is: OANDA is not always
	// reachable without it.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = SystemProxy
	o := Oanda{HTTP: &http.Client{Transport: tr}, Token: tok, Account: acct}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	bars, err := o.Klines(ctx, "OANDA:XAUUSD", "1h", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) < 20 || bars[len(bars)-1].C <= 0 {
		t.Fatalf("%d bars, %+v", len(bars), bars[len(bars)-1])
	}
	days, err := o.Klines(ctx, "OANDA:XAUUSD", "1d", 0, 5)
	if err != nil || len(days) != 5 {
		t.Fatalf("%d days, %v", len(days), err)
	}
	for _, b := range days { // the day opens at London midnight, as the pairs do
		if h, m := time.UnixMilli(b.T).In(london).Hour(), time.UnixMilli(b.T).In(london).Minute(); h != 0 || m != 0 {
			t.Errorf("a day opened at %s", time.UnixMilli(b.T).In(london))
		}
	}
	syms, err := o.Symbols(ctx, "OANDA:XAUUSD", "OANDA:EURUSD")
	if err != nil {
		t.Fatal(err)
	}
	if syms[0].Name != "OANDA:XAUUSD" || syms[0].Tick <= 0 {
		t.Errorf("gold: %+v", syms[0])
	}
	data, err := OandaList(ctx, o.HTTP, o)
	if err != nil {
		t.Fatal(err)
	}
	list, kinds, err := ParseOandaList(data)
	if err != nil {
		t.Fatal(err)
	}
	var gold, eur bool
	for _, in := range list {
		gold, eur = gold || in.ID == "OANDA:XAUUSD", eur || in.ID == "OANDA:EURUSD"
	}
	if !gold || !eur || len(list) < 20 {
		t.Fatalf("%d markets, gold %v, euro %v", len(list), gold, eur)
	}
	if kinds["OANDA:XAUUSD"] != "oanda_commodity" || kinds["OANDA:EURUSD"] != "oanda_forex" {
		t.Fatalf("kinds %v", kinds)
	}
	ts, err := o.Quotes(ctx, []string{"OANDA:XAUUSD", "OANDA:EURUSD"})
	if err != nil || len(ts) != 2 || ts[0].Last <= 0 {
		t.Fatalf("%+v %v", ts, err)
	}
	// Gold is not on this account's stream: its bars are asked for instead.
	sctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	n := 0
	if err := o.Stream(sctx, "OANDA:XAUUSD", "1h", func(b Bar, closed bool, at int64) { n++ }); err != nil && sctx.Err() == nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Errorf("gold: %d bars in 8s", n)
	}
}
