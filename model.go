package main

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenList screen = iota
	screenComments
)

type CommentNode struct {
	Item     *Item
	Depth    int
	Parent   *CommentNode
	Children []*CommentNode
	Expanded bool
	Loaded   bool // children fetched
	Loading  bool // children fetch in flight
}

type Model struct {
	client HNClient
	cache  *Cache

	w, h int

	screen screen

	// list screen state
	stories     []*Item
	listSel     int
	listTop     int // top visible row (in row units; 2 rows per story)
	listLoaded  bool

	// comments screen
	story        *Item
	roots        []*CommentNode
	flat         []*CommentNode // currently visible comments
	commentSel   int
	commentTop   int // top visible line index (rendered lines)
	commentLines []renderedLine
	commentsLoaded bool

	spinner spinner.Model
	loading bool
	status  string
	err     string
}

type renderedLine struct {
	styled    string // pre-styled text for the unselected state (truncated to width-2)
	styledSel string // pre-styled text used when this header line is on the selected node
	nodeIdx   int    // index in flat[], or -1 (spacing)
	isHeader  bool   // header line of a comment (where cursor is drawn)
}

func NewModel(client HNClient) *Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Faint(true)
	return &Model{
		client:  client,
		cache:   NewCache(),
		spinner: sp,
		loading: true,
	}
}

// ---------- messages ----------

type topStoriesMsg struct {
	items []*Item
	err   error
}

type commentsLoadedMsg struct {
	storyID int
	roots   []*CommentNode
	err     error
}

type kidsLoadedMsg struct {
	parentID int
	items    []*Item
}

// ---------- init ----------

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadTopStories())
}

func (m *Model) loadTopStories() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ids, err := m.client.TopStories(ctx)
		if err != nil {
			return topStoriesMsg{err: err}
		}
		if len(ids) > maxStories {
			ids = ids[:maxStories]
		}
		items := FetchItems(ctx, m.client, m.cache, ids)
		// filter dead/deleted
		var out []*Item
		for _, it := range items {
			if it == nil || it.Dead || it.Deleted {
				continue
			}
			out = append(out, it)
		}
		return topStoriesMsg{items: out}
	}
}

func (m *Model) loadComments(story *Item) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items := FetchItems(ctx, m.client, m.cache, story.Kids)
		var roots []*CommentNode
		for _, it := range items {
			if it == nil {
				continue
			}
			roots = append(roots, &CommentNode{Item: it, Depth: 0})
		}
		return commentsLoadedMsg{storyID: story.ID, roots: roots}
	}
}

func (m *Model) loadKids(node *CommentNode) tea.Cmd {
	parentID := node.Item.ID
	ids := append([]int(nil), node.Item.Kids...)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items := FetchItems(ctx, m.client, m.cache, ids)
		return kidsLoadedMsg{parentID: parentID, items: items}
	}
}

func findNode(roots []*CommentNode, id int) *CommentNode {
	for _, r := range roots {
		if r.Item.ID == id {
			return r
		}
		if n := findNode(r.Children, id); n != nil {
			return n
		}
	}
	return nil
}



// ---------- update ----------

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.screen == screenComments {
			m.rebuildComments()
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case topStoriesMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.stories = msg.items
		m.listLoaded = true
		return m, nil

	case commentsLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		if m.story == nil || msg.storyID != m.story.ID {
			return m, nil
		}
		m.roots = msg.roots
		m.commentsLoaded = true
		m.commentSel = 0
		m.commentTop = 0
		m.rebuildComments()
		return m, nil

	case kidsLoadedMsg:
		node := findNode(m.roots, msg.parentID)
		if node == nil {
			return m, nil
		}
		node.Loading = false
		node.Loaded = true
		for _, it := range msg.items {
			if it == nil {
				continue
			}
			node.Children = append(node.Children, &CommentNode{Item: it, Depth: node.Depth + 1, Parent: node})
		}
		node.Expanded = true
		m.rebuildComments()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.err = ""
	m.status = ""
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	}
	if m.screen == screenList {
		return m.handleListKey(msg)
	}
	return m.handleCommentsKey(msg)
}

func (m *Model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "j", "down":
		if m.listSel < len(m.stories)-1 {
			m.listSel++
			m.ensureListSelVisible()
		}
	case "k", "up":
		if m.listSel > 0 {
			m.listSel--
			m.ensureListSelVisible()
		}
	case "g":
		m.listSel = 0
		m.listTop = 0
	case "G":
		m.listSel = len(m.stories) - 1
		m.ensureListSelVisible()
	case "ctrl+n":
		m.listTop++
		m.clampListView()
		m.followListSel()
	case "ctrl+p":
		if m.listTop > 0 {
			m.listTop--
		}
		m.followListSel()
	case "enter":
		if m.listSel < len(m.stories) {
			m.story = m.stories[m.listSel]
			m.screen = screenComments
			m.commentsLoaded = false
			m.roots = nil
			m.flat = nil
			m.commentLines = nil
			m.commentSel = 0
			m.commentTop = 0
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, m.loadComments(m.story))
		}
	case "o":
		if m.listSel < len(m.stories) {
			s := m.stories[m.listSel]
			if s.URL != "" {
				if err := openBrowser(s.URL); err != nil {
					m.err = err.Error()
				}
			}
		}
	case "y":
		if m.listSel < len(m.stories) {
			s := m.stories[m.listSel]
			u := s.URL
			if u == "" {
				u = fmt.Sprintf("https://news.ycombinator.com/item?id=%d", s.ID)
			}
			if err := clipboard.WriteAll(u); err != nil {
				m.err = err.Error()
			} else {
				m.status = "Copied"
			}
		}
	case "r":
		m.loading = true
		m.listLoaded = false
		m.stories = nil
		m.cache = NewCache()
		return m, tea.Batch(m.spinner.Tick, m.loadTopStories())
	}
	return m, nil
}

func (m *Model) handleCommentsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "backspace":
		m.screen = screenList
		m.story = nil
		m.roots = nil
		m.flat = nil
		m.commentLines = nil
		return m, nil
	case "j", "down":
		if m.commentSel < len(m.flat)-1 {
			m.commentSel++
			m.ensureCommentSelVisible()
		}
	case "k", "up":
		if m.commentSel > 0 {
			m.commentSel--
			m.ensureCommentSelVisible()
		}
	case "l":
		if m.commentSel < len(m.flat) {
			n := m.flat[m.commentSel]
			if n.Loading {
				return m, nil
			}
			if !n.Loaded && len(n.Item.Kids) > 0 {
				n.Loading = true
				m.rebuildComments()
				return m, m.loadKids(n)
			}
			if !n.Expanded && len(n.Children) > 0 {
				n.Expanded = true
				m.rebuildComments()
			}
		}
	case "h":
		if m.commentSel < len(m.flat) {
			n := m.flat[m.commentSel]
			if n.Expanded && len(n.Children) > 0 {
				n.Expanded = false
				m.rebuildComments()
			} else if n.Parent != nil {
				// move selection to parent (and collapse parent? spec: "折りたたみ親へ移動")
				// Actually: "選択中のコメントを折りたたみ、親へ移動" — collapse current and move to parent.
				n.Expanded = false
				// find parent index in flat
				for i, fn := range m.flat {
					if fn == n.Parent {
						m.commentSel = i
						break
					}
				}
				m.rebuildComments()
				// re-find selection (parent index after rebuild)
				for i, fn := range m.flat {
					if fn == n.Parent {
						m.commentSel = i
						break
					}
				}
				m.ensureCommentSelVisible()
			}
		}
	case "ctrl+n":
		m.commentTop++
		m.clampCommentView()
		m.followCommentSel()
	case "ctrl+p":
		if m.commentTop > 0 {
			m.commentTop--
		}
		m.followCommentSel()
	case "o":
		if m.story != nil && m.story.URL != "" {
			if err := openBrowser(m.story.URL); err != nil {
				m.err = err.Error()
			}
		}
	case "y":
		if m.story != nil {
			u := m.story.URL
			if u == "" {
				u = fmt.Sprintf("https://news.ycombinator.com/item?id=%d", m.story.ID)
			}
			if err := clipboard.WriteAll(u); err != nil {
				m.err = err.Error()
			} else {
				m.status = "Copied"
			}
		}
	case "r":
		if m.story != nil {
			m.loading = true
			m.commentsLoaded = false
			m.roots = nil
			m.flat = nil
			m.commentLines = nil
			// drop cache for this story's comments by clearing entire cache for simplicity
			m.cache = NewCache()
			return m, tea.Batch(m.spinner.Tick, m.loadComments(m.story))
		}
	}
	return m, nil
}

// ---------- list view geometry ----------

func (m *Model) listViewHeight() int {
	// reserve: keyguide(1) + status(1)
	h := m.h - 2
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) ensureListSelVisible() {
	vh := m.listViewHeight()
	rowsPerStory := 2
	selTop := m.listSel * rowsPerStory
	selBot := selTop + rowsPerStory - 1
	if selTop < m.listTop {
		m.listTop = selTop
	}
	if selBot >= m.listTop+vh {
		m.listTop = selBot - vh + 1
	}
	m.clampListView()
}

func (m *Model) clampListView() {
	totalRows := len(m.stories) * 2
	maxTop := totalRows - m.listViewHeight()
	if maxTop < 0 {
		maxTop = 0
	}
	if m.listTop > maxTop {
		m.listTop = maxTop
	}
	if m.listTop < 0 {
		m.listTop = 0
	}
}

func (m *Model) followListSel() {
	vh := m.listViewHeight()
	rowsPerStory := 2
	selTop := m.listSel * rowsPerStory
	selBot := selTop + rowsPerStory - 1
	if selBot < m.listTop || selTop >= m.listTop+vh {
		// pick nearest visible story
		// candidate index range
		firstVisible := (m.listTop + rowsPerStory - 1) / rowsPerStory
		lastVisible := (m.listTop + vh - 1) / rowsPerStory
		if lastVisible >= len(m.stories) {
			lastVisible = len(m.stories) - 1
		}
		if firstVisible < 0 {
			firstVisible = 0
		}
		if m.listSel < firstVisible {
			m.listSel = firstVisible
		} else if m.listSel > lastVisible {
			m.listSel = lastVisible
		}
	}
}

// ---------- comment view geometry ----------

func (m *Model) commentViewHeight() int {
	// reserve: header(3) + blank(1) + keyguide(1) + status(1)
	h := m.h - 6
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) ensureCommentSelVisible() {
	if len(m.flat) == 0 || len(m.commentLines) == 0 {
		return
	}
	vh := m.commentViewHeight()
	// find first/last line for selected node
	first, last := -1, -1
	for i, l := range m.commentLines {
		if l.nodeIdx == m.commentSel {
			if first == -1 {
				first = i
			}
			last = i
		}
	}
	if first == -1 {
		return
	}
	if first < m.commentTop {
		m.commentTop = first
	}
	if last >= m.commentTop+vh {
		m.commentTop = last - vh + 1
	}
	m.clampCommentView()
}

func (m *Model) clampCommentView() {
	maxTop := len(m.commentLines) - m.commentViewHeight()
	if maxTop < 0 {
		maxTop = 0
	}
	if m.commentTop > maxTop {
		m.commentTop = maxTop
	}
	if m.commentTop < 0 {
		m.commentTop = 0
	}
}

func (m *Model) followCommentSel() {
	if len(m.commentLines) == 0 {
		return
	}
	vh := m.commentViewHeight()
	first, last := -1, -1
	for i, l := range m.commentLines {
		if l.nodeIdx == m.commentSel {
			if first == -1 {
				first = i
			}
			last = i
		}
	}
	if first == -1 {
		return
	}
	if last < m.commentTop || first >= m.commentTop+vh {
		// snap selection to nearest visible node
		bestIdx := -1
		bestDist := 1 << 30
		for i, l := range m.commentLines {
			if i < m.commentTop || i >= m.commentTop+vh {
				continue
			}
			if l.nodeIdx < 0 {
				continue
			}
			d := abs(l.nodeIdx - m.commentSel)
			if d < bestDist {
				bestDist = d
				bestIdx = l.nodeIdx
			}
		}
		if bestIdx >= 0 {
			m.commentSel = bestIdx
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ---------- helpers ----------

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// ---------- string helpers used in views ----------

func padRight(s string, w int) string {
	r := []rune(s)
	if len(r) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(r))
}
