package chapter

import (
	"regexp"
	"strings"
)

var (
	titleLine = regexp.MustCompile(`^第[0-9〇零一二三四五六七八九十百千万]+章`)
	fenceTag  = regexp.MustCompile(`^[a-zA-Z0-9_+-]*$`)
)

// WordCount counts Chinese characters plus one per English word/digit run.
func WordCount(s string) int {
	count := 0
	inWord := false
	for _, r := range s {
		switch {
		case r >= 0x4E00 && r <= 0x9FFF:
			count++
			inWord = false
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			if !inWord {
				count++
				inWord = true
			}
		default:
			inWord = false
		}
	}
	return count
}

// Clean strips code fences and a leading "第X章 标题" line from model output.
func Clean(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	seenContent := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			rest = strings.TrimSpace(strings.TrimSuffix(rest, "```"))
			if rest == "" || fenceTag.MatchString(rest) {
				continue
			}
			trimmed = rest
		} else {
			trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "```"))
		}
		if !seenContent && trimmed != "" {
			seenContent = true
			if titleLine.MatchString(trimmed) {
				continue
			}
		}
		kept = append(kept, trimmed)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}
