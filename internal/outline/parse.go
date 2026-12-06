package outline

import (
	"fmt"
	"strconv"
	"strings"
)

// Entry is one chapter of a generated outline.
type Entry struct {
	Volume  int
	Seq     int
	Title   string
	Summary string
}

// ParseOutline extracts entries from model output. When the expected total
// (volumes*chapters) is supplied, fewer than half of the valid lines is an error.
func ParseOutline(text string, expected ...int) ([]Entry, error) {
	var entries []Entry
	var first string
	skipped := 0

	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "```") {
			continue
		}
		if first == "" {
			first = line
		}
		parts := strings.Split(line, "|")
		if len(parts) != 4 {
			skipped++
			continue
		}
		volume, volErr := strconv.Atoi(strings.TrimSpace(parts[0]))
		seq, seqErr := strconv.Atoi(strings.TrimSpace(parts[1]))
		if volErr != nil || seqErr != nil || volume <= 0 || seq <= 0 {
			skipped++
			continue
		}
		entries = append(entries, Entry{
			Volume:  volume,
			Seq:     seq,
			Title:   strings.TrimSpace(parts[2]),
			Summary: strings.TrimSpace(parts[3]),
		})
	}

	want := 0
	switch {
	case len(expected) >= 2:
		want = expected[0] * expected[1]
	case len(expected) == 1:
		want = expected[0]
	default:
		maxVolume, maxSeq := 0, 0
		for _, e := range entries {
			if e.Volume > maxVolume {
				maxVolume = e.Volume
			}
			if e.Seq > maxSeq {
				maxSeq = e.Seq
			}
		}
		want = maxVolume * maxSeq
	}

	if want > 0 && len(entries)*2 < want {
		return nil, fmt.Errorf("outline: 有效行数 %d（跳过 %d 行），少于要求的 %d 行的一半；首行样例：%q", len(entries), skipped, want, first)
	}
	return entries, nil
}
