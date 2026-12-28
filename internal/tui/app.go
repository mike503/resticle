package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/includefile"
	"github.com/mike503/resticle/internal/pattern"
	"github.com/mike503/resticle/internal/selection"
	"github.com/mike503/resticle/internal/tree"
)

type sortMode int

const (
	sortByName sortMode = iota
	sortBySize
)

// Config controls the interactive explorer.
type Config struct {
	RootPath  string
	Excludes  *excludefile.Doc
	Includes  *includefile.Doc // non-nil runs the include editor
	ReadOnly  bool
	Locks     []*excludefile.Lock // released on exit
	Markers   *pattern.Markers    // exclude-if-present / CACHEDIR.TAG (from config.yml)
	Sources   []string
	ExtraArgs []string
}

// Result is returned after the TUI exits.
type Result struct {
	WroteTo []string
	Saved   bool
	Aborted bool
}

type model struct {
	cfg Config

	root     *tree.Node
	cwd      *tree.Node
	cursor   int
	scroll   int // first visible row (ncdu-style: cursor moves in-view before list scrolls)
	gen      int // bumped on every selection change
	sort     sortMode
	status   string
	width    int
	height   int
	result   Result
	quitting bool
	sel      *selection.Selection
	scan     *scan // the one running scan, if any
	queued   int   // directories on screen still waiting, including that one
	frame    int   // spinner animation
	asking   bool  // the exit popup is open
	onExit   bool  // its Exit button is highlighted
}

// scan is a background coverage walk over the directories on screen, in turn.
type scan struct {
	sel     int        // selection generation it was started for
	cwd     *tree.Node // directory it was started in
	current atomic.Pointer[job]
	stop    atomic.Bool
	done    atomic.Bool
	seen    atomic.Int64 // entries examined so far
}

// job is one directory of a scan.
type job struct {
	path    string
	started time.Time
	run     func(stop *atomic.Bool, seen *atomic.Int64)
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
	stylePopup   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 3).Align(lipgloss.Center)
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
		Save:     key.NewBinding(key.WithKeys("s", "w"), key.WithHelp("s", "save")),
		Sort:     key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "sort name/size")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Include:  key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "include")),
		Exclude:  key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "exclude")),
	}
}

// Run starts the TUI and blocks until exit. Releases cfg.Locks when done.
func Run(cfg Config) (Result, error) {
	defer func() {
		for _, l := range cfg.Locks {
			l.Release()
		}
	}()

	root, err := tree.Root(cfg.RootPath)
	if err != nil {
		return Result{}, err
	}
	if root.IsDir {
		_ = root.EnsureChildren()
	}
	m := model{
		cfg:  cfg,
		root: root,
		cwd:  root,
		sort: sortByName,
		sel: selection.New(selection.Options{
			Root:      cfg.RootPath,
			Excludes:  cfg.Excludes,
			Includes:  cfg.Includes,
			Markers:   cfg.Markers,
			Sources:   cfg.Sources,
			ExtraArgs: cfg.ExtraArgs,
		}),
	}
	m.status = startupStatus(cfg)

	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return Result{}, err
	}
	fm, ok := final.(model)
	if !ok {
		return Result{}, fmt.Errorf("unexpected model type")
	}
	if fm.scan != nil {
		fm.scan.stop.Store(true)
	}
	return fm.result, nil
}

// editing is the file whose lines the ticks stand for.
func (c Config) editing() string {
	if c.Includes != nil {
		return c.Includes.Path
	}
	return c.Excludes.Path
}

func startupStatus(cfg Config) string {
	var parts []string
	if cfg.ReadOnly {
		parts = append(parts, styleRO.Render("READ-ONLY"))
	}
	parts = append(parts, filepath.Base(cfg.editing()))
	parts = append(parts, "s save · q quit")
	return strings.Join(parts, " · ")
}

type tickMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m model) Init() tea.Cmd {
	return tick()
}

// Update handles input, then points the background scan at what is on screen.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tickMsg); ok {
		m.frame++
		m.schedule()
		return m, tick()
	}
	next, cmd := m.handle(msg)
	nm := next.(model)
	if !nm.quitting {
		nm.schedule()
	}
	return nm, cmd
}

// wanted lists directories on screen that a scan could still resolve: visible
// rows first, then the rest of this directory, then the directory itself.
func (m *model) wanted() []string {
	ents := m.entries()
	start := max(0, min(m.scroll-m.parentOffset(), len(ents)))
	end := min(start+m.listHeight(), len(ents))
	var out []string
	if n := m.cursorNode(); n != nil && n.IsDir && m.sel.NeedsScan(n.Path) {
		out = append(out, n.Path)
	}
	for _, group := range [][]*tree.Node{ents[start:end], ents, {m.cwd}} {
		for _, n := range group {
			if n.IsDir && m.sel.NeedsScan(n.Path) {
				out = append(out, n.Path)
			}
		}
	}
	return out
}

// schedule keeps one scan running over what is on screen. It is restarted when
// that changes, or the highlighted directory is one it has not reached.
func (m *model) schedule() {
	want := m.wanted()
	unique := map[string]bool{}
	var paths []string
	for _, p := range want {
		if !unique[p] {
			unique[p] = true
			paths = append(paths, p)
		}
	}
	m.queued = len(paths)
	if s := m.scan; s != nil && !s.done.Load() {
		n := m.cursorNode()
		waiting := n != nil && n.IsDir && m.sel.NeedsScan(n.Path)
		if j := s.current.Load(); s.sel == m.gen && s.cwd == m.cwd && (!waiting || j == nil || j.path == n.Path) {
			return
		}
		s.stop.Store(true)
	}
	m.scan = nil
	if len(paths) == 0 {
		return
	}
	jobs := make([]*job, len(paths))
	for i, p := range paths {
		jobs[i] = &job{path: p, run: m.sel.Scan(p)}
	}
	s := &scan{sel: m.gen, cwd: m.cwd}
	m.scan = s
	go func() {
		for _, j := range jobs {
			if s.stop.Load() {
				break
			}
			j.started = time.Now()
			s.current.Store(j)
			j.run(&s.stop, &s.seen)
		}
		s.done.Store(true)
	}()
}

func (m model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	keys := defaultKeys()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
		return m, nil
	case tea.KeyMsg:
		if m.asking {
			return m.answer(msg.String())
		}
		switch {
		case key.Matches(msg, keys.Quit):
			// Enter must not throw work away by default.
			m.asking, m.onExit = true, !m.sel.Unsaved()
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
				m.apply(func(n *tree.Node) (string, error) { return m.sel.Toggle(n.Path, n.IsDir) })
			}
		case key.Matches(msg, keys.Include):
			if !m.onParentRow() {
				m.apply(func(n *tree.Node) (string, error) { return m.sel.Tick(n.Path, n.IsDir) })
			}
		case key.Matches(msg, keys.Exclude):
			if !m.onParentRow() {
				m.apply(func(n *tree.Node) (string, error) { return m.sel.Untick(n.Path) })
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
			m.save()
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
	h := m.height - 7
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

// apply runs a selection change on the highlighted row.
func (m *model) apply(change func(*tree.Node) (string, error)) {
	if m.cfg.ReadOnly {
		m.status = styleErr.Render("read-only — cannot change selection")
		return
	}
	n := m.cursorNode()
	if n == nil {
		return
	}
	if strings.ContainsAny(n.Path, "\n\r") {
		m.status = styleErr.Render("names containing a newline cannot be written to the file")
		return
	}
	note, err := change(n)
	if err != nil {
		m.status = styleErr.Render(err.Error())
		return
	}
	m.gen++
	m.refreshWhy()
	if note != "" {
		m.status = n.Name + "  " + note
	}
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
	m.status = fmt.Sprintf("%s  %s", n.Name, m.sel.Explain(n.Path))
}

func (m *model) save() {
	if m.cfg.ReadOnly {
		m.status = styleErr.Render("read-only — not saving")
		return
	}
	wrote, err := m.sel.Save()
	for _, path := range wrote {
		if !slices.Contains(m.result.WroteTo, path) {
			m.result.WroteTo = append(m.result.WroteTo, path)
		}
	}
	if err != nil {
		m.status = styleErr.Render(err.Error())
		return
	}
	m.result.Saved = true
	if len(wrote) == 0 {
		m.status = "no changes to save"
		return
	}
	names := make([]string, len(wrote))
	for i, path := range wrote {
		names[i] = filepath.Base(path)
	}
	m.status = "saved " + strings.Join(names, " and ")
}

// answer handles a key while the exit popup is open.
func (m model) answer(k string) (tea.Model, tea.Cmd) {
	exit := false
	switch k {
	case "y", "ctrl+c":
		exit = true
	case "enter", " ":
		exit, m.asking = m.onExit, false
	case "n", "esc":
		m.asking = false
	case "left", "right", "tab", "shift+tab", "h", "l":
		m.onExit = !m.onExit
	}
	if !exit {
		return m, nil
	}
	m.quitting = true
	m.result.Aborted = !m.result.Saved || m.sel.Unsaved()
	return m, tea.Quit
}

func (m model) popup() string {
	question, leave := "Exit application?", "Exit"
	if m.sel.Unsaved() {
		question, leave = "Exit without saving?", "Exit without saving"
	}
	yes, no := "  "+leave+"  ", "  Cancel  "
	if m.onExit {
		yes = styleCursor.Render("[ " + leave + " ]")
	} else {
		no = styleCursor.Render("[ Cancel ]")
	}
	box := stylePopup.Render(question + "\n\n" + yes + "   " + no)
	return lipgloss.Place(max(m.width, lipgloss.Width(box)), m.listHeight(), lipgloss.Center, lipgloss.Center, box)
}

func (m model) View() string {
	if m.quitting {
		return ""
	}
	var b strings.Builder

	name := "resticle excludes"
	if m.cfg.Includes != nil {
		name = "resticle includes"
	}
	title := styleTitle.Render(name)
	if m.cfg.ReadOnly {
		title += " " + styleRO.Render("[RO]")
	}
	path := stylePath.Render(m.cwd.Path)
	state := symbol(m.sel.State(m.cwd.Path, m.cwd.IsDir))
	unsaved := ""
	if m.sel.Unsaved() {
		unsaved = "  " + stylePartial.Render("● unsaved")
	}
	b.WriteString(fmt.Sprintf("%s  %s  %s%s\n", title, state, path, unsaved))
	b.WriteString(stylePath.Render(m.cfg.editing()) + "\n")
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

	if m.asking {
		b.WriteString(m.popup() + "\n")
	} else if rows == 0 {
		msg := "(empty)"
		if err := m.cwd.LoadErr(); err != nil {
			msg = styleErr.Render(err.Error())
		}
		b.WriteString("  " + msg + "\n")
	} else {
		for i := start; i < end; i++ {
			var line string
			if m.hasParentRow() && i == 0 {
				line = "     " + fmt.Sprintf("  %8s  %s", "", styleDir.Render(".."))
			} else {
				n := ents[i-m.parentOffset()]
				line = formatEntry(n, m.sel.State(n.Path, n.IsDir))
			}
			if i == m.cursor {
				line = styleCursor.Render(line)
			}
			b.WriteString(line + "\n")
		}
	}

	b.WriteString(strings.Repeat("─", max(8, m.width)) + "\n")
	help := "space toggle  i/x include/exclude  → open  ← up  pgup/pgdn  S sort  s save  q quit"
	if m.cfg.ReadOnly {
		help = "READ-ONLY  → open  ← up  pgup/pgdn  S sort  q quit"
	}
	b.WriteString(styleHelp.Render(help) + "\n")
	b.WriteString(styleStatus.Render(m.status) + "\n")
	b.WriteString(stylePartial.Render(m.progress()))
	return b.String()
}

func formatEntry(n *tree.Node, st selection.State) string {
	sym := symbol(st)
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
	return fmt.Sprintf("  %s  %8s  %s", sym, size, name)
}

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// progress is the line shown while [?] rows are still being worked out. Quick
// scans are not announced, to avoid flicker.
func (m model) progress() string {
	s := m.scan
	if s == nil || s.done.Load() {
		return ""
	}
	j := s.current.Load()
	if j == nil || time.Since(j.started) < 200*time.Millisecond {
		return ""
	}
	name, err := filepath.Rel(m.cfg.RootPath, j.path)
	if err != nil || name == "." {
		name = j.path
	}
	folders := "folders"
	if m.queued == 1 {
		folders = "folder"
	}
	return fmt.Sprintf("%s scanning %s/ · %d items checked · %d %s to go",
		spinner[m.frame%len(spinner)], name, s.seen.Load(), m.queued, folders)
}

// symbol renders the checkbox: [?] whenever full or partial is not yet certain.
func symbol(st selection.State) string {
	switch {
	case st.Locked:
		return styleBase.Render("[#]")
	case st.Coverage == selection.Full:
		return styleChecked.Render("[x]")
	case st.Coverage == selection.Partial:
		return stylePartial.Render("[-]")
	case st.Coverage == selection.None:
		return styleUncheck.Render("[ ]")
	default:
		return stylePartial.Render("[?]")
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
