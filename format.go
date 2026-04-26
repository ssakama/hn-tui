package main

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
)

func TimeAgo(ts int64, now time.Time) string {
	d := now.Sub(time.Unix(ts, 0))
	if d < 0 {
		d = 0
	}
	mins := int(d.Minutes())
	if mins < 60 {
		if mins <= 1 {
			return "1 minutes ago"
		}
		return fmt.Sprintf("%d minutes ago", mins)
	}
	hours := int(d.Hours())
	if hours < 24 {
		if hours == 1 {
			return "1 hours ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	}
	days := hours / 24
	if days == 1 {
		return "1 days ago"
	}
	return fmt.Sprintf("%d days ago", days)
}

func Domain(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := u.Host
	host = strings.TrimPrefix(host, "www.")
	return host
}

var (
	reAnchor = regexp.MustCompile(`(?is)<a[^>]*href=["']([^"']*)["'][^>]*>(.*?)</a>`)
	reTag    = regexp.MustCompile(`(?is)</?[a-zA-Z][^>]*>`)
)

// SanitizeHTML converts HN comment HTML into plain text per the spec.
func SanitizeHTML(s string) string {
	if s == "" {
		return ""
	}
	// <p> -> blank line + newline. HN comments usually omit the opening <p>
	// for the first paragraph, so inserting before each <p> works fine.
	s = strings.ReplaceAll(s, "<p>", "\n\n")
	s = strings.ReplaceAll(s, "<P>", "\n\n")
	s = strings.ReplaceAll(s, "</p>", "")
	s = strings.ReplaceAll(s, "</P>", "")

	s = reAnchor.ReplaceAllStringFunc(s, func(m string) string {
		sub := reAnchor.FindStringSubmatch(m)
		href, text := sub[1], sub[2]
		text = reTag.ReplaceAllString(text, "")
		text = html.UnescapeString(text)
		href = html.UnescapeString(href)
		if text == "" || text == href {
			return href
		}
		return fmt.Sprintf("%s (%s)", text, href)
	})

	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSpace(s)
	return s
}

// WordWrap wraps text to width, preserving existing newlines, returning lines.
func WordWrap(text string, width int) []string {
	if width <= 0 {
		width = 1
	}
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		if paragraph == "" {
			out = append(out, "")
			continue
		}
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		var line strings.Builder
		for _, w := range words {
			if line.Len() == 0 {
				if runeLen(w) > width {
					for _, chunk := range chunkRunes(w, width) {
						out = append(out, chunk)
					}
					continue
				}
				line.WriteString(w)
				continue
			}
			if line.Len()+1+runeLen(w) > width {
				out = append(out, line.String())
				line.Reset()
				if runeLen(w) > width {
					for _, chunk := range chunkRunes(w, width) {
						out = append(out, chunk)
					}
					continue
				}
				line.WriteString(w)
			} else {
				line.WriteByte(' ')
				line.WriteString(w)
			}
		}
		if line.Len() > 0 {
			out = append(out, line.String())
		}
	}
	return out
}

func runeLen(s string) int { return len([]rune(s)) }

func chunkRunes(s string, n int) []string {
	r := []rune(s)
	var out []string
	for i := 0; i < len(r); i += n {
		j := i + n
		if j > len(r) {
			j = len(r)
		}
		out = append(out, string(r[i:j]))
	}
	return out
}

// Truncate truncates s to width runes, appending … if needed.
func Truncate(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width <= 1 {
		return "…"
	}
	return string(r[:width-1]) + "…"
}
