package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	styleNumber  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDomain  = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	styleAuthor  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleFaint   = lipgloss.NewStyle().Faint(true)
	styleReverse = lipgloss.NewStyle().Reverse(true)
)

func (m *Model) View() string {
	if m.w == 0 || m.h == 0 {
		return ""
	}
	var body string
	switch m.screen {
	case screenList:
		body = m.viewList()
	case screenComments:
		body = m.viewComments()
	}
	return body + "\n" + m.viewKeyguide() + "\n" + m.viewStatus()
}

// ---------- list ----------

func (m *Model) viewList() string {
	vh := m.listViewHeight()
	if !m.listLoaded {
		return strings.Repeat("\n", vh-1)
	}
	rows := make([]string, 0, len(m.stories)*2)
	now := time.Now()
	for i, s := range m.stories {
		num := styleNumber.Render(fmt.Sprintf("%2d.", i+1))
		title := s.Title
		dom := Domain(s.URL)
		var titleLine string
		if dom != "" {
			titleLine = fmt.Sprintf("%s %s %s", num, title, styleDomain.Render("("+dom+")"))
		} else {
			titleLine = fmt.Sprintf("%s %s", num, title)
		}
		titleLine = truncateANSIAware(titleLine, m.w)

		comments := s.Descendants
		meta := fmt.Sprintf("    %d points by %s %s | %d comments",
			s.Score, s.By, TimeAgo(s.Time, now), comments)
		meta = Truncate(meta, m.w)
		metaStyled := styleFaint.Render(meta)

		if i == m.listSel {
			titleLine = styleReverse.Render(stripANSI(titleLine))
			metaStyled = styleReverse.Render(meta)
		}
		rows = append(rows, titleLine, metaStyled)
	}
	// viewport slice
	if m.listTop > len(rows) {
		m.listTop = 0
	}
	end := m.listTop + vh
	if end > len(rows) {
		end = len(rows)
	}
	visible := rows[m.listTop:end]
	for len(visible) < vh {
		visible = append(visible, "")
	}
	return strings.Join(visible, "\n")
}

// ---------- comments ----------

func (m *Model) viewComments() string {
	if m.story == nil {
		return ""
	}
	now := time.Now()
	header := []string{
		m.story.Title,
		m.story.URL,
		styleFaint.Render(fmt.Sprintf("%d points by %s %s | %d comments",
			m.story.Score, m.story.By, TimeAgo(m.story.Time, now), m.story.Descendants)),
	}
	for i, h := range header {
		header[i] = Truncate(h, m.w)
	}

	var bodyLines []string
	if !m.commentsLoaded {
		bodyLines = []string{""}
	} else {
		end := m.commentTop + m.commentViewHeight()
		if end > len(m.commentLines) {
			end = len(m.commentLines)
		}
		if m.commentTop > len(m.commentLines) {
			m.commentTop = 0
		}
		for _, l := range m.commentLines[m.commentTop:end] {
			if l.nodeIdx == m.commentSel && l.nodeIdx >= 0 {
				bodyLines = append(bodyLines, styleReverse.Render(l.plain))
			} else {
				bodyLines = append(bodyLines, l.styled)
			}
		}
	}
	vh := m.commentViewHeight()
	for len(bodyLines) < vh {
		bodyLines = append(bodyLines, "")
	}
	return strings.Join(header, "\n") + "\n\n" + strings.Join(bodyLines, "\n")
}

// rebuildComments flattens visible nodes and renders all lines.
func (m *Model) rebuildComments() {
	m.flat = nil
	m.commentLines = nil
	if m.roots == nil {
		return
	}
	var walk func(n *CommentNode)
	walk = func(n *CommentNode) {
		m.flat = append(m.flat, n)
		if n.Expanded {
			for _, c := range n.Children {
				if c.Item.Dead || c.Item.Deleted {
					// show deleted with depth, not selectable? simplest: show as comment
				}
				walk(c)
			}
		}
	}
	for _, r := range m.roots {
		walk(r)
	}
	now := time.Now()
	for idx, n := range m.flat {
		hasKids := len(n.Item.Kids) > 0
		marker := " "
		if hasKids {
			if n.Expanded {
				marker = "▼"
			} else {
				marker = "▶"
			}
		}
		var badge string
		if hasKids {
			switch {
			case n.Loading:
				badge = " [loading...]"
			case n.Expanded:
				badge = " [-]"
			default:
				badge = fmt.Sprintf(" [+%d]", len(n.Item.Kids))
			}
		}
		indent := strings.Repeat("  ", n.Depth)
		var author, text string
		if n.Item.Deleted || n.Item.Dead {
			author = "[deleted]"
		} else {
			author = n.Item.By
			text = SanitizeHTML(n.Item.Text)
		}
		timeStr := TimeAgo(n.Item.Time, now)
		headPlain := fmt.Sprintf("%s%s %s %s%s", indent, marker, author, timeStr, badge)
		headPlain = Truncate(headPlain, m.w)
		prefix := fmt.Sprintf("%s%s ", indent, marker)
		suffix := " " + timeStr + badge
		headStyled := styleFaint.Render(prefix) + styleFaint.Render(styleAuthor.Render(author)) + styleFaint.Render(suffix)
		headStyled = truncateANSIAware(headStyled, m.w)
		m.commentLines = append(m.commentLines, renderedLine{plain: headPlain, styled: headStyled, nodeIdx: idx})

		bodyWidth := m.w - len(indent)
		if bodyWidth < 10 {
			bodyWidth = 10
		}
		if text != "" {
			for _, line := range WordWrap(text, bodyWidth) {
				ln := indent + line
				m.commentLines = append(m.commentLines, renderedLine{plain: ln, styled: ln, nodeIdx: idx})
			}
		}
		m.commentLines = append(m.commentLines, renderedLine{nodeIdx: -1})
	}
	m.clampCommentView()
}

// ---------- key guide / status ----------

func (m *Model) viewKeyguide() string {
	var s string
	if m.screen == screenList {
		s = "j/k move  ⏎ open  o browser  y copy  r reload  q quit"
	} else {
		s = "j/k move  l expand  h collapse  y copy  r reload  q back"
	}
	s = Truncate(s, m.w)
	return styleFaint.Render(s)
}

func (m *Model) viewStatus() string {
	if m.loading {
		return m.spinner.View() + " Loading"
	}
	if m.err != "" {
		return Truncate("error: "+m.err, m.w)
	}
	if m.status != "" {
		return m.status
	}
	return ""
}

// stripANSI removes ANSI escape sequences. Only used when reapplying styles.
func stripANSI(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		if r == 0x1b {
			in = true
			continue
		}
		if in {
			if r == 'm' {
				in = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// truncateANSIAware truncates by visible-rune width, preserving sequences.
func truncateANSIAware(s string, w int) string {
	if w <= 0 {
		return ""
	}
	var b strings.Builder
	visible := 0
	in := false
	truncated := false
	for _, r := range s {
		if r == 0x1b {
			in = true
			b.WriteRune(r)
			continue
		}
		if in {
			b.WriteRune(r)
			if r == 'm' {
				in = false
			}
			continue
		}
		if visible >= w {
			truncated = true
			break
		}
		if visible == w-1 {
			// reserve for ellipsis if we still have content remaining
			// peek by writing rune; check after
		}
		b.WriteRune(r)
		visible++
	}
	if truncated {
		// replace last visible rune with …
		out := b.String()
		// strip last visible char
		runes := []rune(out)
		// find last non-escape rune index
		for i := len(runes) - 1; i >= 0; i-- {
			if runes[i] != 0x1b {
				// we want to drop printable; simpler: just append …
				break
			}
		}
		// ensure not exceeding w by replacing last printable with …
		return replaceLastPrintable(out, "…")
	}
	return b.String()
}

func replaceLastPrintable(s, repl string) string {
	runes := []rune(s)
	in := false
	lastIdx := -1
	for i, r := range runes {
		if r == 0x1b {
			in = true
			continue
		}
		if in {
			if r == 'm' {
				in = false
			}
			continue
		}
		lastIdx = i
	}
	if lastIdx < 0 {
		return s + repl
	}
	return string(runes[:lastIdx]) + repl + string(runes[lastIdx+1:])
}
