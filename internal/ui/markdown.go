package ui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

// Terminal styles for the Markdown viewer mode. Headings are bold cyan,
// code is light cyan, quotes are dim italic with a vertical bar prefix, links
// are blue with a dim target. Underline is deliberately avoided: lipgloss
// emits per-character sequences for underlined text, which would spam resets
// into the viewer canvas.
var (
	mdH1Sty     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	mdHSty      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	mdCodeSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	mdQuoteSty  = lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("8"))
	mdBoldSty   = lipgloss.NewStyle().Bold(true)
	mdItalicSty = lipgloss.NewStyle().Italic(true)
	mdStrikeSty = lipgloss.NewStyle().Strikethrough(true)
	mdLinkSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	mdURLSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	mdHRSty     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

var (
	reImage   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]*)\)`)
	reLink    = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)
	reBold    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reBoldU   = regexp.MustCompile(`__([^_]+)__`)
	reItalic  = regexp.MustCompile(`\*([^*]+)\*`)
	reItalicU = regexp.MustCompile(`_([^_]+)_`)
	reStrike  = regexp.MustCompile(`~~([^~]+)~~`)
	reHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reBullet  = regexp.MustCompile(`^(\s*)([-*+])\s+(.*)$`)
	reOrdered = regexp.MustCompile(`^(\s*)(\d+)([.)])\s+(.*)$`)
)

// renderMarkdown renders a Markdown source into styled terminal output for
// the viewer. width is the display width used for horizontal rules; long
// lines are not wrapped here — the viewer viewport handles wrapping.
func renderMarkdown(src string, width int) string {
	var out []string
	inCode := false
	for _, line := range strings.Split(src, "\n") {
		if isCodeFence(line) {
			inCode = !inCode
			continue
		}
		if inCode {
			out = append(out, mdCodeSty.Render(line))
			continue
		}
		out = append(out, renderMarkdownLine(line, width))
	}
	return strings.Join(out, "\n")
}

// isCodeFence reports whether line opens or closes a fenced code block.
func isCodeFence(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// isHR reports whether line is a Markdown horizontal rule: three or more
// repeated '-', '*' or '_' characters with at most three leading spaces.
func isHR(line string) bool {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 {
		return false
	}
	c := t[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != c {
			return false
		}
	}
	return true
}

// renderMarkdownLine renders one non-fenced Markdown line.
func renderMarkdownLine(line string, width int) string {
	if m := reHeading.FindStringSubmatch(line); m != nil {
		level := len(m[1])
		text := renderInline(m[2])
		if level == 1 {
			return mdH1Sty.Render(text)
		}
		return mdHSty.Render(text)
	}
	if isHR(line) {
		w := min(width, 78)
		if w < 1 {
			w = 1
		}
		return mdHRSty.Render(strings.Repeat("─", w))
	}
	if after, ok := strings.CutPrefix(strings.TrimSpace(line), ">"); ok {
		return mdQuoteSty.Render("▏ " + renderInline(strings.TrimSpace(after)))
	}
	if m := reBullet.FindStringSubmatch(line); m != nil {
		return m[1] + "• " + renderInline(m[3])
	}
	if m := reOrdered.FindStringSubmatch(line); m != nil {
		return m[1] + m[2] + ". " + renderInline(m[4])
	}
	return renderInline(line)
}

// renderInline applies inline Markdown styling: code spans, images, links,
// bold, italic and strikethrough. Inline code is protected first so its
// content is never styled further.
func renderInline(s string) string {
	parts := strings.Split(s, "`")
	for i := range parts {
		if i%2 == 1 {
			parts[i] = mdCodeSty.Render(parts[i])
			continue
		}
		parts[i] = styleEmphasis(parts[i])
	}
	return strings.Join(parts, "")
}

// styleEmphasis applies link, bold, italic and strikethrough markup. Styled
// output contains no markup characters, so sequential passes never re-match
// already styled text.
func styleEmphasis(s string) string {
	s = reImage.ReplaceAllStringFunc(s, func(match string) string {
		m := reImage.FindStringSubmatch(match)
		alt := m[1]
		if alt == "" {
			alt = m[2]
		}
		return mdURLSty.Render("[img: " + alt + "]")
	})
	s = reLink.ReplaceAllStringFunc(s, func(match string) string {
		m := reLink.FindStringSubmatch(match)
		text := m[1]
		if text == "" {
			text = m[2]
		}
		out := mdLinkSty.Render(text)
		if m[2] != "" && m[2] != text {
			out += mdURLSty.Render(" (" + m[2] + ")")
		}
		return out
	})
	s = reBold.ReplaceAllStringFunc(s, func(match string) string {
		return mdBoldSty.Render(reBold.FindStringSubmatch(match)[1])
	})
	s = reBoldU.ReplaceAllStringFunc(s, func(match string) string {
		return mdBoldSty.Render(reBoldU.FindStringSubmatch(match)[1])
	})
	s = reItalic.ReplaceAllStringFunc(s, func(match string) string {
		return mdItalicSty.Render(reItalic.FindStringSubmatch(match)[1])
	})
	s = reItalicU.ReplaceAllStringFunc(s, func(match string) string {
		return mdItalicSty.Render(reItalicU.FindStringSubmatch(match)[1])
	})
	s = reStrike.ReplaceAllStringFunc(s, func(match string) string {
		return mdStrikeSty.Render(reStrike.FindStringSubmatch(match)[1])
	})
	return s
}
