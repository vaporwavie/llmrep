package main

import "strings"

// price is USD per million tokens. Cache multipliers follow the Anthropic
// pricing model: read = 0.1x input, 5m write = 1.25x, 1h write = 2x.
type price struct {
	in, out float64
}

// Matched by substring, first hit wins — keep more specific IDs first.
// Sticker prices as of 2026-07 (Sonnet 5 intro pricing ignored).
var priceTable = []struct {
	match string
	p     price
}{
	{"fable-5", price{10, 50}},
	{"mythos", price{10, 50}},
	{"opus-4-1", price{15, 75}},
	{"opus-4-2", price{15, 75}},
	{"opus-4-5", price{5, 25}},
	{"opus-4-6", price{5, 25}},
	{"opus-4-7", price{5, 25}},
	{"opus-4-8", price{5, 25}},
	{"opus-4", price{15, 75}}, // opus 4.0, dated IDs
	{"opus-3", price{15, 75}},
	{"3-opus", price{15, 75}},
	{"sonnet-5", price{3, 15}},
	{"sonnet-4", price{3, 15}},
	{"3-7-sonnet", price{3, 15}},
	{"3-5-sonnet", price{3, 15}},
	{"3-sonnet", price{3, 15}},
	{"haiku-4-5", price{1, 5}},
	{"3-5-haiku", price{0.8, 4}},
	{"3-haiku", price{0.25, 1.25}},
}

const (
	cacheReadMult = 0.1
	cache5mMult   = 1.25
	cache1hMult   = 2.0
)

// cost computes the USD cost of tok on model. ok is false when the model has
// no pricing entry (cost is then 0).
func cost(model string, tok Tokens) (usd float64, ok bool) {
	for _, row := range priceTable {
		if strings.Contains(model, row.match) {
			m := 1e-6
			return float64(tok.Input)*row.p.in*m +
					float64(tok.Output)*row.p.out*m +
					float64(tok.CacheRead)*row.p.in*cacheReadMult*m +
					float64(tok.Cache5m)*row.p.in*cache5mMult*m +
					float64(tok.Cache1h)*row.p.in*cache1hMult*m,
				true
		}
	}
	return 0, false
}
