package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/pattern"
	"github.com/mike503/resticle/internal/tree"
)

type sortMode int

const (
	sortByName sortMode = iota
	sortBySize
)

// Config controls the interactive explorer.
type Config struct {
	RootPath string
	Doc      *excludefile.Doc
	ReadOnly bool
	Lock     *excludefile.Lock // released on exit when non-nil
	Markers  *pattern.Markers  // exclude-if-present / CACHEDIR.TAG (from config.yml)
}

// Result is returned after the TUI exits.
type Result struct {
	WroteTo string
	Saved   bool
	Aborted bool
}

type model struct {
	cfg Config

	root     *tree.Node
	cwd      *tree.Node
	cursor   int
	scroll   int // first visible row (ncdu-style: cursor moves in-view before list scrolls)
	sort     sortMode
	status   string
	width    int
	height   int
	result   Result
	quitting bool
	checker  pattern.Checker
}

var (
	styleTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	stylePath    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleChecked = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	stylePartial = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	styleUncheck = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleCursor  = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleHelp    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleStatus  = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	styleErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	styleDir     = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	styleLink    = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	styleBase    = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
	styleRO      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
)

type keyMap struct {
	Up       key.Binding
	Down     key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Enter    key.Binding
	Back     key.Binding
	Toggle   key.Binding
	Save     key.Binding
	Sort     key.Binding
	Quit     key.Binding
	Include  key.Binding
	Exclude  key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		PageUp:   key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
		PageDown: key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page down")),
		Enter:    key.NewBinding(key.WithKeys("enter", "right", "l"), key.WithHelp("→/enter", "open")),
		Back:     key.NewBinding(key.WithKeys("left", "h", "backspace"), key.WithHelp("←/h", "up dir")),
		Toggle:   key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "toggle")),
		Save:     key.NewBinding(key.WithKeys("w", "s"), key.WithHelp("w", "write")),
		Sort:     key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "sort name/size")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Include:  key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "include")),
		Exclude:  key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "exclude")),
	}
}

// Run starts the TUI and blocks until exit. Releases cfg.Lock when done.
func Run(cfg Config) (Result, error) {
	defer func() {
		if cfg.Lock != nil {
			cfg.Lock.Release()
		}
	}()

	globs, paths := cfg.Doc.SplitForRoot(cfg.RootPath)
	markers := cfg.Markers
	if markers == nil {
		markers = pattern.DefaultMarkers()
	}
	var stack tree.Excluder
	pm := pattern.NewMatcher(globs)
	if !pm.Empty() || !markers.Empty() {
		stack = &pattern.Stack{Patterns: pm, Markers: markers}
	}
	var book tree.PathBook
	if len(paths) > 0 {
		book = excludefile.NewPathSet(paths)
	}

	root, err := tree.RootWithMarkers(cfg.RootPath, stack, markers, book)
	if err != nil {
		return Result{}, err
	}
	if root.IsDir {
		_ = root.EnsureChildren()
	}
	m := model{
		cfg:     cfg,
		root:    root,
		cwd:     root,
		sort:    sortByName,
		checker: stack,
	}
	if m.checker == nil {
		m.checker = pm
	}
	m.status = startupStatus(cfg, globs, paths, markers)
	m.refreshWhy()

	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return Result{}, err
	}
	fm, ok := final.(model)
	if !ok {
		return Result{}, fmt.Errorf("unexpected model type")
	}
	return fm.result, nil
}

func startupStatus(cfg Config, globs, paths []string, markers *pattern.Markers) string {
	var parts []string
	if cfg.ReadOnly {
		parts = append(parts, styleRO.Render("READ-ONLY"))
	}
	parts = append(parts, filepath.Base(cfg.Doc.Path))
	if n := len(globs); n > 0 {
		parts = append(parts, fmt.Sprintf("%d glob(s)", n))
	}
	if n := len(paths); n > 0 {
		parts = append(parts, fmt.Sprintf("%d path(s)", n))
	}
	if markers != nil && !markers.Empty() {
		parts = append(parts, "markers on")
	}
	parts = append(parts, "w save · q quit")
	return strings.Join(parts, " · ")
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	keys := defaultKeys()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
		return m, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keys.Quit):
			m.quitting = true
			m.result.Aborted = !m.result.Saved
			return m, tea.Quit
		case key.Matches(msg, keys.Up):
			if m.cursor > 0 {
				m.cursor--
				m.ensureCursorVisible()
				m.refreshWhy()
			}
		case key.Matches(msg, keys.Down):
			if m.cursor < m.rowCount()-1 {
				m.cursor++
				m.ensureCursorVisible()
				m.refreshWhy()
			}
		case key.Matches(msg, keys.PageUp):
			m.pageBy(-m.listHeight())
			m.refreshWhy()
		case key.Matches(msg, keys.PageDown):
			m.pageBy(m.listHeight())
			m.refreshWhy()
		case key.Matches(msg, keys.Enter):
			if m.onParentRow() {
				m.leaveDir()
			} else {
				m.enterDir()
			}
		case key.Matches(msg, keys.Back):
			m.leaveDir()
		case key.Matches(msg, keys.Toggle):
			if !m.onParentRow() {
				m.toggleCursor()
			}
		case key.Matches(msg, keys.Include):
			if !m.onParentRow() {
				m.setCursor(tree.Checked)
			}
		case key.Matches(msg, keys.Exclude):
			if !m.onParentRow() {
				m.setCursor(tree.Unchecked)
			}
		case key.Matches(msg, keys.Sort):
			if m.sort == sortByName {
				m.sort = sortBySize
				m.status = "sort: size"
			} else {
				m.sort = sortByName
				m.status = "sort: name"
			}
			m.cursor = m.parentOffset()
			m.scroll = 0
			m.ensureCursorVisible()
			m.refreshWhy()
		case key.Matches(msg, keys.Save):
			return m.saveAndMaybeQuit()
		}
	}
	return m, nil
}

func (m model) hasParentRow() bool {
	return m.cwd != nil && m.cwd.Parent != nil
}

func (m model) parentOffset() int {
	if m.hasParentRow() {
		return 1
	}
	return 0
}

func (m model) onParentRow() bool {
	return m.hasParentRow() && m.cursor == 0
}

func (m model) rowCount() int {
	return m.parentOffset() + len(m.entries())
}

func (m model) listHeight() int {
	h := m.height - 6
	if h < 3 {
		h = 3
	}
	return h
}

func (m *model) pageBy(delta int) {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	max := m.rowCount() - 1
	if max < 0 {
		max = 0
	}
	if m.cursor > max {
		m.cursor = max
	}
	// Keep relative position in the page when paging (ncdu-ish).
	m.scroll += delta
	m.clampScroll()
	m.ensureCursorVisible()
}

// ensureCursorVisible adjusts scroll so cursor stays in the viewport.
// Cursor moves within the page first; the list only scrolls at the edges.
func (m *model) ensureCursorVisible() {
	h := m.listHeight()
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	} else if m.cursor >= m.scroll+h {
		m.scroll = m.cursor - h + 1
	}
	m.clampScroll()
}

func (m *model) clampScroll() {
	h := m.listHeight()
	rows := m.rowCount()
	maxScroll := rows - h
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
}

func (m *model) entries() []*tree.Node {
	if m.cwd == nil {
		return nil
	}
	kids := m.cwd.VisibleChildren()
	return sortEntries(kids, m.sort)
}

func sortEntries(kids []*tree.Node, mode sortMode) []*tree.Node {
	if len(kids) == 0 {
		return kids
	}
	out := make([]*tree.Node, len(kids))
	copy(out, kids)
	if mode == sortBySize {
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].Size > out[j].Size
		})
	}
	return out
}

func (m *model) cursorNode() *tree.Node {
	if m.onParentRow() {
		return nil
	}
	ents := m.entries()
	idx := m.cursor - m.parentOffset()
	if idx < 0 || idx >= len(ents) {
		return nil
	}
	return ents[idx]
}

func (m *model) enterDir() {
	n := m.cursorNode()
	if n == nil || !n.IsDir {
		return
	}
	_ = n.EnsureChildren()
	m.cwd = n
	m.cursor = m.parentOffset()
	m.scroll = 0
	if err := n.LoadErr(); err != nil {
		m.status = styleErr.Render(err.Error())
	} else {
		m.refreshWhy()
	}
}

func (m *model) leaveDir() {
	if m.cwd == nil || m.cwd.Parent == nil {
		m.status = "at root"
		return
	}
	parent := m.cwd.Parent
	name := m.cwd.Name
	m.cwd = parent
	ents := m.entries()
	m.cursor = m.parentOffset()
	for i, e := range ents {
		if e.Name == name {
			m.cursor = i + m.parentOffset()
			break
		}
	}
	m.scroll = 0
	m.ensureCursorVisible()
	m.refreshWhy()
}

func (m *model) toggleCursor() {
	if m.cfg.ReadOnly {
		m.status = styleErr.Render("read-only — cannot change selection")
		return
	}
	n := m.cursorNode()
	if n == nil {
		return
	}
	if n.BaseExcluded {
		pat := n.BasePattern
		if pat == "" {
			pat = "global pattern"
		}
		m.status = styleErr.Render(fmt.Sprintf("%s locked by %q (press g later / edit file)", n.Name, pat))
		return
	}
	n.Toggle()
	m.refreshWhy()
}

func (m *model) setCursor(s tree.State) {
	if m.cfg.ReadOnly {
		m.status = styleErr.Render("read-only — cannot change selection")
		return
	}
	n := m.cursorNode()
	if n == nil {
		return
	}
	if n.BaseExcluded {
		m.toggleCursor()
		return
	}
	n.SetState(s)
	m.refreshWhy()
}

func (m *model) refreshWhy() {
	if m.onParentRow() {
		m.status = "..  parent directory"
		return
	}
	n := m.cursorNode()
	if n == nil {
		return
	}
	why := "include"
	switch {
	case n.BaseExcluded && n.BasePattern != "":
		why = "exclude: " + n.BasePattern
		if n.Parent != nil && n.Parent.BaseExcluded && n.Parent.Path != n.Path {
			why = "exclude: under " + n.BasePattern
		}
	case n.BaseExcluded:
		why = "exclude: base pattern"
	case n.State == tree.Unchecked && n.Explicit:
		why = "exclude: " + n.Path
	case n.State == tree.Unchecked && n.Parent != nil && n.Parent.State == tree.Unchecked:
		why = "exclude: parent"
	case n.State == tree.Unchecked:
		why = "exclude"
	case n.State == tree.Partial:
		why = "partial"
	default:
		why = explainChecker(m.checker, n.Path)
	}
	m.status = fmt.Sprintf("%s  %s", n.Name, why)
}

func explainChecker(c pattern.Checker, path string) string {
	if c == nil {
		return "include"
	}
	if s, ok := c.(*pattern.Stack); ok {
		return s.Explain(path)
	}
	if pm, ok := c.(*pattern.Matcher); ok {
		return pm.Explain(path)
	}
	r := pattern.Check(c, path)
	if r.Excluded {
		if r.Pattern != "" {
			return "exclude: " + r.Pattern
		}
		return "exclude"
	}
	return "include"
}

func (m model) saveAndMaybeQuit() (tea.Model, tea.Cmd) {
	if m.cfg.ReadOnly {
		m.status = styleErr.Render("read-only — not saving")
		return m, nil
	}
	generated := pattern.GenerateDenylist(m.root)
	if err := m.cfg.Doc.MergeSave(m.cfg.RootPath, generated); err != nil {
		m.status = styleErr.Render(err.Error())
		return m, nil
	}
	m.result.Saved = true
	m.result.Aborted = false
	m.result.WroteTo = m.cfg.Doc.Path
	m.status = fmt.Sprintf("wrote %s (%s)", m.cfg.Doc.Path, pattern.WriteSummary(generated))
	m.quitting = true
	return m, tea.Quit
}

func (m model) View() string {
	if m.quitting {
		return ""
	}
	var b strings.Builder

	title := styleTitle.Render("resticle")
	if m.cfg.ReadOnly {
		title += " " + styleRO.Render("[RO]")
	}
	path := stylePath.Render(m.cwd.Path)
	state := stateStyle(m.cwd.State).Render(m.cwd.State.Symbol())
	b.WriteString(fmt.Sprintf("%s  %s  %s\n", title, state, path))
	b.WriteString(stylePath.Render(m.cfg.Doc.Path) + "\n")
	b.WriteString(strings.Repeat("─", max(8, m.width)) + "\n")

	ents := m.entries()
	rows := m.rowCount()
	listHeight := m.listHeight()
	m.clampScroll()
	start := m.scroll
	end := start + listHeight
	if end > rows {
		end = rows
	}

	if rows == 0 {
		msg := "(empty)"
		if err := m.cwd.LoadErr(); err != nil {
			msg = styleErr.Render(err.Error())
		}
		b.WriteString("  " + msg + "\n")
	} else {
		for i := start; i < end; i++ {
			var line string
			if m.hasParentRow() && i == 0 {
				line = "  " + styleUncheck.Render("[ ]") + fmt.Sprintf("  %8s  %s", "", styleDir.Render(".."))
			} else {
				n := ents[i-m.parentOffset()]
				line = formatEntry(n)
			}
			if i == m.cursor {
				line = styleCursor.Render(line)
			}
			b.WriteString(line + "\n")
		}
	}

	b.WriteString(strings.Repeat("─", max(8, m.width)) + "\n")
	help := "space toggle  i/x include/exclude  → open  ← up  pgup/pgdn  S sort  w save  q quit"
	if m.cfg.ReadOnly {
		help = "READ-ONLY  → open  ← up  pgup/pgdn  S sort  q quit"
	}
	b.WriteString(styleHelp.Render(help) + "\n")
	b.WriteString(styleStatus.Render(m.status))
	return b.String()
}

func formatEntry(n *tree.Node) string {
	var sym string
	if n.BaseExcluded {
		sym = styleBase.Render(tree.BaseSymbol())
	} else {
		sym = stateStyle(n.State).Render(n.State.Symbol())
	}
	size := formatSize(n.Size)
	name := n.Name
	switch {
	case n.IsSymlink:
		tgt := n.LinkTarget
		if tgt == "" {
			tgt = "?"
		}
		name = styleLink.Render(name + " → " + tgt)
		size = "symlink"
	case n.IsDir:
		name = styleDir.Render(name + "/")
	}
	if n.BaseExcluded && n.BasePattern != "" {
		name = name + styleBase.Render("  ← "+n.BasePattern)
	}
	return fmt.Sprintf("  %s  %8s  %s", sym, size, name)
}

func stateStyle(s tree.State) lipgloss.Style {
	switch s {
	case tree.Checked:
		return styleChecked
	case tree.Partial:
		return stylePartial
	default:
		return styleUncheck
	}
}

func formatSize(n int64) string {
	const (
		kb = 1000
		mb = 1000 * kb
		gb = 1000 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1fG", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1fM", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1fK", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%dB", n)
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
