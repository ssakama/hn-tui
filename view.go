package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	styleNumber = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDomain = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	styleAuthor      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleAuthorFaint = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Faint(true)
	styleCursor      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleTitle  = lipgloss.NewStyle().Bold(true)
	styleFaint  = lipgloss.NewStyle().Faint(true)
)

const cursorOff = "  "

var cursorOn = styleCursor.Render("▶") + " "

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
	innerW := m.w - 2
	if innerW < 1 {
		innerW = 1
	}
	for i, s := range m.stories {
		num := styleNumber.Render(fmt.Sprintf("%2d.", i+1))
		title := s.Title
		if i == m.listSel {
			title = styleTitle.Render(title)
		}
		dom := Domain(s.URL)
		var titleLine string
		if dom != "" {
			titleLine = fmt.Sprintf("%s %s %s", num, title, styleDomain.Render("("+dom+")"))
		} else {
			titleLine = fmt.Sprintf("%s %s", num, title)
		}
		titleLine = truncateANSIAware(titleLine, innerW)

		meta := fmt.Sprintf("  %d points by %s %s | %d comments",
			s.Score, s.By, TimeAgo(s.Time, now), s.Descendants)
		meta = Truncate(meta, innerW)
		metaStyled := styleFaint.Render(meta)

		cursor := cursorOff
		if i == m.listSel {
			cursor = cursorOn
		}
		rows = append(rows, cursor+titleLine, cursorOff+metaStyled)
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
		styleTitle.Render(m.story.Title),
		m.story.URL,
		styleFaint.Render(fmt.Sprintf("%d points by %s %s | %d comments",
			m.story.Score, m.story.By, TimeAgo(m.story.Time, now), m.story.Descendants)),
	}
	for i, h := range header {
		header[i] = truncateANSIAware(h, m.w)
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
			cursor := cursorOff
			text := l.styled
			if l.isHeader && l.nodeIdx == m.commentSel {
				cursor = cursorOn
				text = l.styledSel
			}
			bodyLines = append(bodyLines, cursor+text)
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
	innerW := m.w - 2
	if innerW < 1 {
		innerW = 1
	}
	for idx, n := range m.flat {
		hasKids := len(n.Item.Kids) > 0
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
		suffix := " " + timeStr + badge
		headBase := func(authorStyled string) string {
			return styleFaint.Render(indent) + authorStyled + styleFaint.Render(suffix)
		}
		headStyled := truncateANSIAware(headBase(styleAuthorFaint.Render(author)), innerW)
		headStyledSel := truncateANSIAware(headBase(styleAuthor.Render(author)), innerW)
		m.commentLines = append(m.commentLines, renderedLine{styled: headStyled, styledSel: headStyledSel, nodeIdx: idx, isHeader: true})

		bodyWidth := innerW - len(indent)
		if bodyWidth < 10 {
			bodyWidth = 10
		}
		if text != "" {
			for _, line := range WordWrap(text, bodyWidth) {
				ln := indent + line
				m.commentLines = append(m.commentLines, renderedLine{styled: ln, nodeIdx: idx})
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
		s = "j/k move  l expand  h collapse  o browser  y copy  r reload  q back"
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
