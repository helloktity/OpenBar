package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	kitlog "github.com/go-kit/log"
	"github.com/philippseith/signalr"
)

// hubMarket is biquote's hub as the tests have it: Subscribe pushes the
// ticks it was handed, one at a time.
type hubMarket struct {
	signalr.Hub
	pushes []any
}

func (h *hubMarket) Subscribe(symbols []string) {
	for _, p := range h.pushes {
		h.Clients().Caller().Send("ReceiveTick", p)
		time.Sleep(5 * time.Millisecond)
	}
}

// bqHubServer is biquote's API and hub together: an ohlc of one open bar,
// a latest tick, and a hub pushing what pushes says.
func bqHubServer(t *testing.T, open Bar, pushes []any) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/XAUUSD/ohlc", func(w http.ResponseWriter, r *http.Request) {
		bar, _ := json.Marshal(map[string]any{
			"openTime": time.UnixMilli(open.T).UTC().Format(time.RFC3339),
			"open":     open.O, "high": open.H, "low": open.L, "close": open.C,
			"tickVolume": open.V, "isOpen": true,
		})
		fmt.Fprintf(w, `{"symbol":"XAUUSD","bars":[%s]}`, bar)
	})
	mux.HandleFunc("/api/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"XAUUSD":{"symbol":"XAUUSD","mid":3649.5,"dayDiffPercent":1}}`)
	})
	srv, err := signalr.NewServer(context.Background(),
		signalr.HubFactory(func() signalr.HubInterface { return &hubMarket{pushes: pushes} }),
		signalr.Logger(kitlog.NewNopLogger(), false))
	if err != nil {
		t.Fatalf("the hub does not start: %v", err)
	}
	srv.MapHTTP(signalr.WithHTTPServeMux(mux), "/hubs/tick")
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// tickNow is a tick of XAUUSD at at, priced mid.
func tickNow(at time.Time, mid float64) biquoteTick {
	return biquoteTick{Symbol: "XAUUSD", Mid: mid, DayDiffPercent: 2, Timestamp: at.UTC().Format(time.RFC3339Nano)}
}

// The watchlist is priced by the hub's ticks, the REST answer only a floor.
func TestBiquoteHubWatch(t *testing.T) {
	now := time.Now().UTC()
	srv := bqHubServer(t, Bar{}, []any{tickNow(now, 3652.5), tickNow(now, 3653.5)})
	b := Biquote{HTTP: srv.Client(), Base: srv.URL, Every: time.Hour} // the floor never comes
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var mu sync.Mutex
	var lasts []float64
	err := b.Watch(ctx, []string{"BQ:XAUUSD"}, func(tk Ticker) {
		mu.Lock()
		lasts = append(lasts, tk.Last)
		mu.Unlock()
	})
	if err == nil {
		t.Fatal("Watch ended without its context")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lasts) < 3 || lasts[len(lasts)-2] != 3652.5 || lasts[len(lasts)-1] != 3653.5 {
		t.Fatalf("the ticks are %v", lasts)
	}
	if lasts[0] != 3649.5 {
		t.Fatalf("the floor is not asked first: %v", lasts)
	}
}

// A closed market's quote is pushed again every few seconds. The open bar
// stays the feed's own: the dead tick does not price it, nor close it.
func TestBiquoteHubStreamStaleTick(t *testing.T) {
	m := time.Now().UTC().Add(-6 * time.Hour).Truncate(time.Minute)
	seed := Bar{T: m.UnixMilli(), O: 3794.172, H: 3795.934, L: 3794.172, C: 3794.721, V: 131}
	srv := bqHubServer(t, seed, []any{tickNow(m.Add(39*time.Second), 3795.08)})
	b := Biquote{HTTP: srv.Client(), Base: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	var open []Bar
	err := b.Stream(ctx, "BQ:XAUUSD", "1m", func(bar Bar, closed bool, at int64) {
		if closed {
			t.Errorf("the dead tick closed the bar: %+v", bar)
			return
		}
		mu.Lock()
		open = append(open, bar)
		mu.Unlock()
	})
	if err == nil {
		t.Fatal("Stream ended without its context")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(open) == 0 {
		t.Fatal("the feed's open bar never came")
	}
	for _, bar := range open {
		if bar.C != seed.C || bar.H != seed.H || bar.L != seed.L || bar.T != seed.T {
			t.Fatalf("the dead tick priced the open bar: %+v", bar)
		}
	}
}

// The chart's open bar is the ticks': its close moves on every one, and the
// first tick of a new window closes it.
func TestBiquoteHubStream(t *testing.T) {
	m := time.Now().UTC().Truncate(time.Minute)
	seed := Bar{T: m.UnixMilli(), O: 3650, H: 3651, L: 3649, C: 3650, V: 7}
	pushes := []any{
		tickNow(m.Add(30*time.Second), 3652),
		tickNow(m.Add(40*time.Second), 3653),
		tickNow(m.Add(65*time.Second), 3655), // a minute on: the bar before it closes
		tickNow(m.Add(70*time.Second), 3656),
	}
	srv := bqHubServer(t, seed, pushes)
	b := Biquote{HTTP: srv.Client(), Base: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var mu sync.Mutex
	var open []Bar
	var closed []Bar
	err := b.Stream(ctx, "BQ:XAUUSD", "1m", func(bar Bar, isClosed bool, at int64) {
		mu.Lock()
		defer mu.Unlock()
		if isClosed {
			closed = append(closed, bar)
			return
		}
		open = append(open, bar)
	})
	if err == nil {
		t.Fatal("Stream ended without its context")
	}
	mu.Lock()
	defer mu.Unlock()
	// The floor repeats the feed's own bar; the ticks' bars come on top of it.
	for _, want := range []struct {
		t, close float64
	}{{float64(m.UnixMilli()), 3652}, {float64(m.UnixMilli()), 3653}, {float64(m.Add(time.Minute).UnixMilli()), 3656}} {
		if !slices.ContainsFunc(open, func(b Bar) bool { return float64(b.T) == want.t && b.C == want.close }) {
			t.Fatalf("no bar closing at %v in %v", want.close, open)
		}
	}
	if !slices.ContainsFunc(open, func(b Bar) bool { return b.H == 3653 }) {
		t.Fatalf("the high does not follow the ticks: %v", open)
	}
	if len(closed) != 1 || closed[0].T != m.UnixMilli() || closed[0].C != 3653 || closed[0].L != 3649 {
		t.Fatalf("the closed bar is %v", closed)
	}
	if last := open[len(open)-1]; last.T != m.Add(time.Minute).UnixMilli() || last.O != 3655 {
		t.Fatalf("the new bar opens at the tick: %+v", last)
	}
}
