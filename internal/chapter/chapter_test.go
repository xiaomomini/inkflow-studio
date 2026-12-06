package chapter

import "testing"

func TestWordCount(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 0},
		{"chinese only", "你好世界", 4},
		{"english words", "hello world", 2},
		{"mixed", "hello 你好 world", 4},
		{"punctuation ignored", "第一章，他走进屋里。", 8},
		{"digits count as one word", "2026年价格为50元", 7},
		{"symbols only", "!@#$%^", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WordCount(tt.text); got != tt.want {
				t.Fatalf("WordCount(%q) = %d, want %d", tt.text, got, tt.want)
			}
		})
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"plain", "正文第一段\n\n正文第二段", "正文第一段\n\n正文第二段"},
		{"fenced with title", "```markdown\n第一章 怪客\n正文第一段\n正文第二段\n```", "正文第一段\n正文第二段"},
		{"spaces and title", "  ```\n  第一章 怪客  \n  正文  \n  ```  ", "正文"},
		{"empty", "", ""},
		{"whitespace only", "  \n\n  ", ""},
		{"only first title line", "第一章 怪客\n正文里提到第一章 怪客", "正文里提到第一章 怪客"},
		{"arabic chapter number", "第1章 怪客\n正文", "正文"},
		{"inline fence", "```正文```", "正文"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clean(tt.text); got != tt.want {
				t.Fatalf("Clean(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
