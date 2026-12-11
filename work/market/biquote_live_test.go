package market

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestBiquoteLive asks biquote itself. CANDLE_LIVE=1 turns it on.
func TestBiquoteLive(t *testing.T) {
	if os.Getenv("CANDLE_LIVE") == "" {
		t.Skip("CANDLE_LIVE is not set")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = SystemProxy
	b := Biquote{HTTP: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
	ctx := context.Background()
	bars, err := b.Klines(ctx, "BQ:XAUUSD", "5m", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) < 20 {
		t.Fatalf("%d bars", len(bars))
	}
	for _, c := range bars {
		if c.H < c.L || c.H < c.O || c.H < c.C || c.L > c.O || c.L > c.C {
			t.Fatalf("a bar goes the wrong way: %+v", c)
		}
	}
	if bars[len(bars)-1].T < time.Now().Add(-time.Hour).UnixMilli() {
		t.Fatalf("the newest bar opens at %v", time.UnixMilli(bars[len(bars)-1].T))
	}
	syms, err := b.Symbols(ctx, "BQ:XAUUSD")
	if err != nil || syms[0].Tick <= 0 || syms[0].Desc == "" {
		t.Fatalf("%+v, %v", syms, err)
	}
	cat, err := BiquoteList(ctx, b.HTTP)
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := ParseBiquoteList(cat)
	if err != nil || len(list) < 50 {
		t.Fatalf("%d markets, %v", len(list), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ticks := 0
	err = b.Watch(ctx, []string{"BQ:XAUUSD"}, func(Ticker) { ticks++; cancel() })
	if ticks == 0 {
		t.Fatalf("no tick: %v", err)
	}
}

// TestBiquoteLiveStream asks biquote's hub for a gold chart: the open bar
// comes, and its close moves on with the ticks. CANDLE_LIVE=1 turns it on.
func TestBiquoteLiveStream(t *testing.T) {
	if os.Getenv("CANDLE_LIVE") == "" {
		t.Skip("CANDLE_LIVE is not set")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = SystemProxy
	b := Biquote{HTTP: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	bars, closes := 0, map[float64]bool{}
	err := b.Stream(ctx, "BQ:XAUUSD", "1m", func(bar Bar, closed bool, at int64) {
		bars++
		closes[bar.C] = true
	})
	if bars == 0 || len(closes) < 2 {
		t.Fatalf("%d bars, %d prices, %v", bars, len(closes), err)
	}
}
