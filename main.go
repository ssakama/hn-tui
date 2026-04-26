package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	debug := flag.Bool("debug", false, "log to stderr")
	flag.Parse()

	var w io.Writer = io.Discard
	if *debug {
		w = os.Stderr
	} else {
		path := os.Getenv("HN_TUI_LOG")
		if path != "" {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
			if err == nil {
				defer f.Close()
				w = f
			}
		}
	}
	log.SetOutput(w)

	m := NewModel(NewHNClient())
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
