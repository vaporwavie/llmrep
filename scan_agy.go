package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// agyModelNames maps Antigravity's internal model enums to the display IDs
// its conversation metadata uses. Unknown enums are kept as-is.
var agyModelNames = map[string]string{
	"MODEL_PLACEHOLDER_M530": "gemini-4-hydrogen-high",
	"MODEL_PLACEHOLDER_M532": "gemini-4-neon-high",
	"MODEL_PLACEHOLDER_M533": "gemini-4-neon-medium",
	"MODEL_PLACEHOLDER_M534": "gemini-4-neon-low",
	"MODEL_PLACEHOLDER_M535": "gemini-4-neon-xhigh",
}

const agyUsageStart = "model_usage:{"

var (
	agyCreatedRe = regexp.MustCompile(`created_at:\{seconds:(\d+)`)
	agyCascadeRe = regexp.MustCompile(`cascade_id:"([^"]+)"`)
	agyModelRe   = regexp.MustCompile(`(?:^|\s)model:(\S+)`)
	agyMessageRe = regexp.MustCompile(`(?:^|\s)message_id:"([^"]+)"`)
	agyInputRe   = regexp.MustCompile(`(?:^|\s)input_tokens:(\d+)`)
	agyOutputRe  = regexp.MustCompile(`(?:^|\s)output_tokens:(\d+)`)
	agyCacheRe   = regexp.MustCompile(`(?:^|\s)cache_read_tokens:(\d+)`)
)

// scanAgyLogs reads the model_usage records Antigravity CLI writes into its
// debug logs. The same message appears in several log lines, so the message
// ID is the global dedupe key.
func scanAgyLogs(cutoff time.Time, root string) ([]Entry, error) {
	logs, err := filepath.Glob(filepath.Join(root, "log", "*.log"))
	if err != nil {
		return nil, err
	}
	var entries []Entry
	seen := make(map[string]struct{})
	for _, path := range logs {
		scanAgyFile(&entries, cutoff, seen, path)
	}
	return entries, nil
}

func scanAgyFile(entries *[]Entry, cutoff time.Time, seen map[string]struct{}, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, agyUsageStart)
		if i < 0 {
			continue
		}
		e, msgID, ok := parseAgyUsage(line[i+len(agyUsageStart):], line)
		if !ok {
			continue
		}
		if _, dup := seen[msgID]; dup {
			continue
		}
		seen[msgID] = struct{}{}
		if !cutoff.IsZero() && e.TS.Before(cutoff) {
			continue
		}
		e.CostUSD, e.Priced = cost(e.Source, e.ModelProvider, e.Model, e.Tokens)
		*entries = append(*entries, e)
	}
}

// parseAgyUsage reads one model_usage body (the text after "model_usage:{")
// and the surrounding log line for timestamp and cascade. Zero-valued fields
// are omitted by the log writer, so every count is optional.
func parseAgyUsage(body, line string) (Entry, string, bool) {
	if end := strings.IndexByte(body, '}'); end >= 0 {
		body = body[:end]
	}
	msgID := matchString(agyMessageRe, body)
	rawModel := matchString(agyModelRe, body)
	created := matchInt(agyCreatedRe, line)
	if msgID == "" || rawModel == "" || created == 0 {
		return Entry{}, "", false
	}

	tok := Tokens{
		Input:     matchInt(agyInputRe, body),
		Output:    matchInt(agyOutputRe, body),
		CacheRead: matchInt(agyCacheRe, body),
	}
	if tok.Input == 0 && tok.Output == 0 && tok.CacheRead == 0 {
		return Entry{}, "", false
	}

	model, known := agyModelNames[rawModel]
	if !known {
		model = rawModel
	}
	return Entry{
		TS:            time.Unix(created, 0).Local(),
		Source:        sourceAgy,
		ModelProvider: "google",
		Model:         model,
		Project:       "unknown",
		SessionID:     shortSID(matchString(agyCascadeRe, line)),
		Tokens:        tok,
	}, msgID, true
}

func matchString(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

func matchInt(re *regexp.Regexp, s string) int64 {
	n, err := strconv.ParseInt(matchString(re, s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
