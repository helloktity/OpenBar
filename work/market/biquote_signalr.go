package market

import (
	"context"
	"fmt"
	"net/http"
	"time"

	kitlog "github.com/go-kit/log"
	"github.com/philippseith/signalr"
)

// biquote's ticks come over SignalR, the REST API staying as the floor: one
// ticket at a time, and no rate limit against the hub.

// biquoteFresh is how old a pushed tick may be and still be the open bar's
// close: a closed market's last quote is pushed again every few seconds, hours
// after it was made, and it would price the open bar away from the feed's own.
const biquoteFresh = 2 * time.Minute

// bqReceiver takes the hub's ticks, dropping the ones it cannot store: a
// stalled reader must not stall the socket.
type bqReceiver struct {
	ticks chan biquoteTick
}

// ReceiveTick is the hub's push, named as the hub sends it.
func (r *bqReceiver) ReceiveTick(t biquoteTick) {
	select {
	case r.ticks <- t:
	default: // a stalled reader drops a tick, the next one is just as good
	}
}

// hub connects to biquote's hub, subscribing to the markets' codes, and to
// their candles of interval where interval is not "". The subscriptions are
// asked for again after each reconnect: a new socket starts with none.
func (b Biquote) hub(ctx context.Context, codes []string, interval string) (signalr.Client, *bqReceiver, error) {
	r := &bqReceiver{ticks: make(chan biquoteTick, 64)}
	c := b.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	client, err := signalr.NewClient(ctx,
		signalr.WithHttpConnection(ctx, b.base()+"/hubs/tick", signalr.WithHTTPClient(c)),
		signalr.WithReceiver(r),
		signalr.Logger(kitlog.NewNopLogger(), false))
	if err != nil {
		return nil, nil, fmt.Errorf("biquote hub: %w", err)
	}
	client.Start()
	go func() {
		sent := false
		for ctx.Err() == nil {
			switch {
			case client.State() != signalr.ClientConnected:
				sent = false // the next socket holds no subscription yet
			case sent:
			default:
				if interval != "" {
					client.Send("SubscribeCandles", codes, interval)
				}
				client.Send("Subscribe", codes)
				sent = true
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()
	return client, r, nil
}

// Watch follows the markets' mid prices: the hub's ticks, and the REST API's
// answer every few seconds as a floor under a dropped socket.
func (b Biquote) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	codes := make([]string, 0, len(symbols))
	for _, s := range symbols {
		code, err := biquoteCode(s)
		if err != nil {
			return err
		}
		codes = append(codes, code)
	}
	client, r, err := b.hub(ctx, codes, "")
	if err != nil {
		return err
	}
	defer client.Stop()
	if ticks, err := b.Quotes(ctx, symbols); err == nil { // priced at once, not in five seconds
		for _, t := range ticks {
			fn(t)
		}
	}
	rest := time.NewTicker(b.every(biquoteRest))
	defer rest.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case t := <-r.ticks:
			fn(t.ticker())
		case <-rest.C:
			if ticks, err := b.Quotes(ctx, symbols); err == nil {
				for _, t := range ticks {
					fn(t)
				}
			}
		}
	}
}

// Stream follows the newest bar of interval from the hub's ticks: each tick
// is the open bar's close, its high and its low, and the first tick of a new
// window closes the bar before it, as biquote's own candles close.
func (b Biquote) Stream(ctx context.Context, symbol, interval string, fn func(bar Bar, closed bool, at int64)) error {
	if g, ok, err := groupingOf(interval, biquoteLengths, time.UTC); err != nil || ok {
		if err != nil {
			return err
		}
		return g.stream(ctx, b, symbol, fn) // its base's ticks, grouped
	}
	code, err := biquoteCode(symbol)
	if err != nil {
		return err
	}
	iv, ok := ParseInterval(interval)
	if !ok {
		return fmt.Errorf("biquote: no bars of %q", interval)
	}
	seed, err := b.ohlc(ctx, code, interval, 0, 1) // the open bar so far
	if err != nil {
		return fmt.Errorf("biquote stream: %w", err)
	}
	var cur Bar
	if len(seed) > 0 {
		cur = seed[len(seed)-1]
	}
	client, r, err := b.hub(ctx, []string{code}, "")
	if err != nil {
		return err
	}
	defer client.Stop()
	rest := time.NewTicker(b.every(biquoteRest)) // the feed's own bar, a floor under a dropped socket
	defer rest.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-rest.C:
			bars, err := b.ohlc(ctx, code, interval, 0, 1)
			if err != nil || len(bars) == 0 {
				continue
			}
			nb := bars[len(bars)-1]
			if nb.T < cur.T {
				continue // the feed's open bar closes before the ticks' one: stale
			}
			if nb.T > cur.T && cur.T != 0 {
				fn(cur, true, time.Now().UnixMilli())
			}
			cur = nb // biquote's open bar is the whole of the ticks, ours is a part
			fn(cur, false, time.Now().UnixMilli())
		case t := <-r.ticks:
			p := t.price()
			if t.Symbol != code || p <= 0 {
				continue
			}
			at := t.at()
			if at == 0 {
				at = time.Now().UnixMilli()
			}
			if time.Since(time.UnixMilli(at)) > biquoteFresh {
				continue // a dead quote pushed again
			}
			if k := iv.bucket(at, time.UTC, false); k > cur.T { // a new window
				if cur.T != 0 {
					fn(cur, true, at)
				}
				cur = Bar{T: k, O: p, H: p, L: p, C: p}
			} else if k < cur.T {
				continue // older than the open bar: it was priced already
			}
			cur.C = p
			if p > cur.H || cur.H == 0 {
				cur.H = p
			}
			if p < cur.L || cur.L == 0 {
				cur.L = p
			}
			cur.V++ // a tick is one of the count a bar's volume is on this feed
			fn(cur, false, at)
		}
	}
}
