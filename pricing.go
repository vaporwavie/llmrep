package main

import "strings"

// price is USD per million tokens. These are API-equivalent rates; agent
// subscriptions may not incur metered API charges.
type price struct {
	in, out, cacheRead, cacheWrite, cache5m, cache1h float64
}

type priceRow struct {
	match string
	p     price
}

// Matched by substring, first hit wins — keep more specific IDs first.
// Anthropic sticker prices as of 2026-07.
var anthropicPrices = []priceRow{
	{"fable-5", anthropicPrice(10, 50)},
	{"mythos", anthropicPrice(10, 50)},
	{"opus-4-1", anthropicPrice(15, 75)},
	{"opus-4-2", anthropicPrice(15, 75)},
	{"opus-4-5", anthropicPrice(5, 25)},
	{"opus-4-6", anthropicPrice(5, 25)},
	{"opus-4-7", anthropicPrice(5, 25)},
	{"opus-4-8", anthropicPrice(5, 25)},
	{"opus-4", anthropicPrice(15, 75)},
	{"opus-3", anthropicPrice(15, 75)},
	{"3-opus", anthropicPrice(15, 75)},
	{"sonnet-5", anthropicPrice(3, 15)},
	{"sonnet-4", anthropicPrice(3, 15)},
	{"3-7-sonnet", anthropicPrice(3, 15)},
	{"3-5-sonnet", anthropicPrice(3, 15)},
	{"3-sonnet", anthropicPrice(3, 15)},
	{"haiku-4-5", anthropicPrice(1, 5)},
	{"3-5-haiku", anthropicPrice(0.8, 4)},
	{"3-haiku", anthropicPrice(0.25, 1.25)},
}

// OpenAI standard-processing prices as of 2026-08. Codex-only models without
// a published API rate are deliberately left unpriced.
var openAIPrices = []priceRow{
	{"gpt-5.6-sol", price{in: 5, cacheRead: 0.5, cacheWrite: 6.25, out: 30}},
	{"gpt-5.6-terra", price{in: 2, cacheRead: 0.2, cacheWrite: 2.5, out: 12}},
	{"gpt-5.6-luna", price{in: 0.2, cacheRead: 0.02, cacheWrite: 0.25, out: 1.2}},
	{"gpt-5.5-pro", price{in: 30, out: 180}},
	{"gpt-5.5", price{in: 5, cacheRead: 0.5, out: 30}},
	{"gpt-5.4-mini", price{in: 0.75, cacheRead: 0.075, out: 4.5}},
	{"gpt-5.4-nano", price{in: 0.2, cacheRead: 0.02, out: 1.25}},
	{"gpt-5.4-pro", price{in: 30, out: 180}},
	{"gpt-5.4", price{in: 2.5, cacheRead: 0.25, out: 15}},
	{"gpt-5.3-codex", price{in: 1.75, cacheRead: 0.175, out: 14}},
	{"gpt-5.2-codex", price{in: 1.75, cacheRead: 0.175, out: 14}},
	{"gpt-5.2-pro", price{in: 21, out: 168}},
	{"gpt-5.2", price{in: 1.75, cacheRead: 0.175, out: 14}},
}

func anthropicPrice(in, out float64) price {
	return price{in: in, out: out, cacheRead: in * 0.1, cache5m: in * 1.25, cache1h: in * 2}
}

// cost computes the API-equivalent USD cost of tok. ok is false when the
// model/provider pair has no pricing entry.
func cost(_ string, provider, model string, tok Tokens) (usd float64, ok bool) {
	var table []priceRow
	switch provider {
	case "anthropic", "claude_code":
		table = anthropicPrices
	case "openai":
		table = openAIPrices
	default:
		return 0, false
	}
	for _, row := range table {
		matched := strings.Contains(model, row.match)
		if provider == "openai" {
			// Avoid assigning a base model's rate to variants such as Spark
			// unless that variant has its own published row.
			matched = model == row.match || strings.HasPrefix(model, row.match+"-20")
		}
		if matched {
			m := 1e-6
			return float64(tok.Input)*row.p.in*m +
					float64(tok.Output)*row.p.out*m +
					float64(tok.CacheRead)*row.p.cacheRead*m +
					float64(tok.CacheWrite)*row.p.cacheWrite*m +
					float64(tok.Cache5m)*row.p.cache5m*m +
					float64(tok.Cache1h)*row.p.cache1h*m,
				true
		}
	}
	return 0, false
}
