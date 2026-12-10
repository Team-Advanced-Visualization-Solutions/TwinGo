package ui

import (
	"strings"
	"testing"
)

// TestRenderMarkdownHeadings checks that headings keep their text and get
// ANSI styling, while plain text stays unstyled.
func TestRenderMarkdownHeadings(t *testing.T) {
	out := renderMarkdown("# Title\n\n## Sub\n\nplain line", 80)
	text := plain(out)
	if !strings.Contains(text, "Title") || !strings.Contains(text, "Sub") || !strings.Contains(text, "plain line") {
		t.Fatalf("heading text must survive rendering, got %q", out)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatal("headings must be styled with ANSI codes")
	}
	if strings.Contains(text, "#") {
		t.Fatalf("heading markers must not survive, got %q", out)
	}
}

// TestRenderMarkdownInline checks bold, inline code and links: the text is
// kept, markup markers are consumed and the result is styled.
func TestRenderMarkdownInline(t *testing.T) {
	out := renderMarkdown("**bold** and `code` and [link](http://x)", 80)
	text := plain(out)
	for _, want := range []string{"bold", "code", "link", "http://x"} {
		if !strings.Contains(text, want) {
			t.Fatalf("inline text %q must survive, got %q", want, out)
		}
	}
	if strings.Contains(text, "**") || strings.Contains(text, "`") {
		t.Fatalf("markup markers must not survive, got %q", out)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatal("inline markup must be styled with ANSI codes")
	}
}

// TestRenderMarkdownListsQuoteHR checks bullets, blockquotes, horizontal
// rules and ordered lists.
func TestRenderMarkdownListsQuoteHR(t *testing.T) {
	out := renderMarkdown("- item\n\n> quote\n\n---\n\n1. first", 80)
	if !strings.Contains(out, "• item") {
		t.Fatalf("bullet must be rendered, got %q", out)
	}
	if !strings.Contains(out, "▏ quote") {
		t.Fatalf("blockquote prefix must be rendered, got %q", out)
	}
	if !strings.Contains(out, strings.Repeat("─", 3)) {
		t.Fatalf("horizontal rule must be rendered, got %q", out)
	}
	if !strings.Contains(out, "1. first") {
		t.Fatalf("ordered list must be rendered, got %q", out)
	}
}

// TestRenderMarkdownCodeFence checks that fenced code keeps its content but
// the fence markers disappear.
func TestRenderMarkdownCodeFence(t *testing.T) {
	out := renderMarkdown("```go\nfmt.Println()\n```", 80)
	if !strings.Contains(out, "fmt.Println()") {
		t.Fatalf("code content must survive, got %q", out)
	}
	if strings.Contains(out, "```") {
		t.Fatalf("fence markers must not survive, got %q", out)
	}
}

// TestRenderMarkdownPlainUnstyled checks that text without markup is never
// touched with ANSI codes.
func TestRenderMarkdownPlainUnstyled(t *testing.T) {
	out := renderMarkdown("just text", 80)
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("plain text must stay unstyled, got %q", out)
	}
	if out != "just text" {
		t.Fatalf("plain text must be unchanged, got %q", out)
	}
}
