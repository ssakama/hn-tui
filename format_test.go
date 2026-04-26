package main

import (
	"strings"
	"testing"
	"time"
)

func TestTimeAgo(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	cases := []struct {
		delta time.Duration
		want  string
	}{
		{30 * time.Second, "1 minutes ago"},
		{5 * time.Minute, "5 minutes ago"},
		{2 * time.Hour, "2 hours ago"},
		{48 * time.Hour, "2 days ago"},
	}
	for _, c := range cases {
		got := TimeAgo(now.Add(-c.delta).Unix(), now)
		if got != c.want {
			t.Errorf("delta=%v got %q want %q", c.delta, got, c.want)
		}
	}
}

func TestDomain(t *testing.T) {
	cases := map[string]string{
		"https://www.example.com/foo":  "example.com",
		"https://news.ycombinator.com": "news.ycombinator.com",
		"":                             "",
	}
	for in, want := range cases {
		if got := Domain(in); got != want {
			t.Errorf("Domain(%q)=%q want %q", in, got, want)
		}
	}
}

func TestSanitizeHTML(t *testing.T) {
	in := `Hello &amp; world<p>line2 <i>italic</i> <a href="https://x.test/">link</a><p>same: <a href="https://y.test/">https://y.test/</a>`
	got := SanitizeHTML(in)
	want := "Hello & world\n\nline2 italic link (https://x.test/)\n\nsame: https://y.test/"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestWordWrap(t *testing.T) {
	got := WordWrap("the quick brown fox", 10)
	want := []string{"the quick", "brown fox"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestTruncate(t *testing.T) {
	if Truncate("hello world", 8) != "hello w…" {
		t.Errorf("got %q", Truncate("hello world", 8))
	}
	if Truncate("hi", 10) != "hi" {
		t.Errorf("unexpected truncate")
	}
}
