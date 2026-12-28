package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The house palette; no other colours.
var (
	tuiPurple = lipgloss.Color("#7D56F4")
	tuiPink   = lipgloss.Color("#F25D94")
	tuiMint   = lipgloss.Color("#04B575")
	tuiRed    = lipgloss.Color("#FF5F5F")
	tuiGray   = lipgloss.Color("#767676")
	tuiCream  = lipgloss.Color("#FFFDF5")
)

type tuiKeys struct {
	Up          key.Binding
	Down        key.Binding
	Filter      key.Binding
	CycleStatus key.Binding
	Detail      key.Binding
	Edit        key.Binding
	Open        key.Binding
	Scroll      key.Binding
	Clear       key.Binding
	Quit        key.Binding
}

func defaultTUIKeys() tuiKeys {
	return tuiKeys{
		Up:          key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:        key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Filter:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		CycleStatus: key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "status")),
		Detail:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "details")),
		Edit:        key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "note")),
		Open:        key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "url")),
		Scroll:      key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "scroll")),
		Clear:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

func (k tuiKeys) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Filter, k.CycleStatus, k.Detail, k.Edit, k.Open, k.Quit}
}

func (k tuiKeys) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Filter, k.CycleStatus},
		{k.Detail, k.Edit, k.Open, k.Scroll, k.Clear, k.Quit},
	}
}

// cmdTUI browses saved entries in a table, or prints plain rows when there is
// no terminal or --plain is given.
func cmdTUI(raw []string) error {
	a, err := parseArgs(raw, []string{"s", "status", "c", "category"}, []string{"plain"})
	if err != nil {
		return err
	}
	inv, err := load()
	if err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(a.pos, " "))
	status, category := a.first("s", "status"), a.first("c", "category")
	if status != "" && statusRank(status) == len(statuses) {
		return fmt.Errorf("unknown status %q (see `tool help`)", status)
	}
	if category != "" && inv.category(category) == nil {
		return fmt.Errorf("unknown category %q (see categories.toml)", category)
	}
	if a.bools["plain"] || !isTerminal(os.Stdin) || !isTerminal(os.Stderr) || os.Getenv("TERM") == "dumb" {
		tuiPlain(os.Stdout, inv, filterTUI(inv, query, status, category))
		return nil
	}
	final, err := tea.NewProgram(newTUIModel(inv, query, status, category), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return err
	}
	if m, ok := final.(*tuiModel); ok && m.chosen != "" {
		fmt.Println(m.chosen)
	}
	return nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// tuiPlain prints one tab-separated row per entry:
// slug, status, category, stars, url, purpose, decision, note.
func tuiPlain(w io.Writer, inv *Inventory, tools []*Tool) {
	for _, t := range tools {
		stars := ""
		if f, ok := inv.facts(t); ok {
			stars = shortCount(f.Stars)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", t.Slug, t.Status, t.Category, stars,
			toolLink(t), t.Purpose, t.Decision, t.Note)
	}
}

func toolLink(t *Tool) string {
	if t.Repo != "" {
		return "https://github.com/" + t.Repo
	}
	return t.URL
}

// filterTUI returns the entries matching every filter, ordered like the README:
// status, then stars, then slug.
func filterTUI(inv *Inventory, query, status, category string) []*Tool {
	terms := strings.Fields(strings.ToLower(query))
	out := make([]*Tool, 0, len(inv.Tools))
	for _, t := range inv.Tools {
		if status != "" && t.Status != status {
			continue
		}
		if category != "" && t.Category != category {
			continue
		}
		if !toolMatches(inv, t, terms) {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := statusRank(out[i].Status), statusRank(out[j].Status)
		if ri != rj {
			return ri < rj
		}
		fi, _ := inv.facts(out[i])
		fj, _ := inv.facts(out[j])
		if fi.Stars != fj.Stars {
			return fi.Stars > fj.Stars
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

func toolMatches(inv *Inventory, t *Tool, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	f, _ := inv.facts(t)
	hay := strings.ToLower(strings.Join([]string{
		t.Name, t.Slug, t.Repo, t.Status, t.Category, t.Purpose, t.Decision, t.Note,
		f.Description, strings.Join(f.Topics, " "),
	}, " "))
	for _, term := range terms {
		if !strings.Contains(hay, term) {
			return false
		}
	}
	return true
}

type tuiModel struct {
	inv          *Inventory
	shown        []*Tool
	table        table.Model
	input        textinput.Model
	noteInput    textinput.Model
	help         help.Model
	keys         tuiKeys
	query        string
	status       string
	category     string
	filtering    bool
	detail       bool
	editing      bool
	detailScroll int
	statusMsg    string
	statusErr    bool
	width        int
	height       int
	chosen       string
	shownCount   int
}

func newTUIModel(inv *Inventory, query, status, category string) *tuiModel {
	m := &tuiModel{
		inv: inv, keys: defaultTUIKeys(), query: query, status: status, category: category,
		width: 80, height: 24,
	}
	m.input = textinput.New()
	m.input.Placeholder = "name, purpose, status, category…"
	m.input.CharLimit = 80
	m.input.SetValue(query)
	m.input.CursorEnd()
	m.noteInput = textinput.New()
	m.noteInput.Prompt = ""
	m.noteInput.Placeholder = "personal note (one line)"
	m.noteInput.SetValue("")
	m.help = help.New()
	m.table = table.New(table.WithFocused(true), table.WithStyles(tuiTableStyles()))
	m.resize()
	return m
}

func tuiTableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().Bold(true).Foreground(tuiPink).Padding(0, 1)
	s.Cell = lipgloss.NewStyle().Padding(0, 1)
	s.Selected = lipgloss.NewStyle().Bold(true).Foreground(tuiCream).Background(tuiPurple)
	return s
}

func (m *tuiModel) Init() tea.Cmd {
	return nil
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	if m.editing {
		var cmd tea.Cmd
		m.noteInput, cmd = m.noteInput.Update(msg)
		return m, cmd
	}
	if m.filtering {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *tuiModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if m.editing {
		m.statusMsg, m.statusErr = "", false
		switch s {
		case "ctrl+c":
			return m, tea.Quit
		case "esc":
			m.stopEditing()
			return m, nil
		case "enter":
			return m, m.saveNote()
		case "pgup":
			m.scrollDetail(-m.detailPage())
			return m, nil
		case "pgdown":
			m.scrollDetail(m.detailPage())
			return m, nil
		}
		var cmd tea.Cmd
		m.noteInput, cmd = m.noteInput.Update(msg)
		return m, cmd
	}
	if m.filtering {
		switch s {
		case "esc":
			m.filtering = false
			m.input.Blur()
			m.input.SetValue("")
			m.query = ""
			m.applyFilter()
			return m, nil
		case "enter":
			m.filtering = false
			m.input.Blur()
			m.query = strings.TrimSpace(m.input.Value())
			m.applyFilter()
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.query = strings.TrimSpace(m.input.Value())
		m.applyFilter()
		return m, cmd
	}
	m.statusMsg, m.statusErr = "", false
	switch s {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "o":
		if t := m.selectedTool(); t != nil {
			m.chosen = toolLink(t)
			return m, tea.Quit
		}
		return m, nil
	case "e":
		if m.selectedTool() != nil {
			if !m.detail {
				m.openDetail()
			}
			return m, m.startEditing()
		}
		return m, nil
	case "enter":
		if m.selectedTool() != nil {
			if m.detail {
				m.closeDetail()
			} else {
				m.openDetail()
			}
		}
		return m, nil
	case "esc":
		if m.detail {
			m.closeDetail()
			return m, nil
		}
		if m.query != "" || m.status != "" || m.category != "" {
			m.query, m.status, m.category = "", "", ""
			m.input.SetValue("")
			m.applyFilter()
		}
		return m, nil
	case "/":
		if m.detail {
			m.closeDetail()
		}
		m.filtering = true
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		cmd := m.input.Focus()
		return m, cmd
	case "s":
		m.status = nextTUIStatus(m.status)
		m.applyFilter()
		return m, nil
	case "pgup":
		if m.detail {
			m.scrollDetail(-m.detailPage())
			return m, nil
		}
	case "pgdown":
		if m.detail {
			m.scrollDetail(m.detailPage())
			return m, nil
		}
	}
	before := m.table.Cursor()
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	if m.detail && m.table.Cursor() != before {
		m.detailScroll = 0
	}
	return m, cmd
}

func nextTUIStatus(current string) string {
	order := []string{""}
	for _, st := range statuses {
		order = append(order, st.Name)
	}
	for i, name := range order {
		if name == current {
			return order[(i+1)%len(order)]
		}
	}
	return ""
}

func (m *tuiModel) resize() {
	selected := ""
	if t := m.selectedTool(); t != nil {
		selected = t.Slug
	}
	l := m.layout()
	tableW := m.tableWidth()
	// Clear rows first: changing the column count with rows of the old width
	// would index past the new columns while the table re-renders them.
	m.table.SetRows(nil)
	m.table.SetColumns(tuiColumns(tableW))
	m.table.SetWidth(tableW)
	m.table.SetHeight(l.contentHeight)
	m.input.SetWidth(max(20, l.width-2))
	m.help.SetWidth(l.width)
	m.resizeNoteInput()
	m.applyFilterTo(selected)
}

// contentWidth is the table-only frame width: wide terminals stop at 84 columns.
func (m *tuiModel) contentWidth() int {
	w := m.width
	if w < 32 {
		w = 32
	}
	if w > 84 {
		w = 84
	}
	return w
}

func tuiColumns(w int) []table.Column {
	switch {
	case w >= 72:
		rest := max(10, w-2*5-20-9-13-6)
		return []table.Column{
			{Title: "Name", Width: 20}, {Title: "Status", Width: 9},
			{Title: "Category", Width: 13}, {Title: "Purpose", Width: rest},
			{Title: "Stars", Width: 6},
		}
	case w >= 48:
		rest := max(10, w-2*3-18-9)
		return []table.Column{
			{Title: "Name", Width: 18}, {Title: "Status", Width: 9}, {Title: "Purpose", Width: rest},
		}
	default:
		rest := max(8, w-2*2-12)
		return []table.Column{
			{Title: "Name", Width: 12}, {Title: "Purpose", Width: rest},
		}
	}
}

func (m *tuiModel) applyFilter() {
	selected := ""
	if t := m.selectedTool(); t != nil {
		selected = t.Slug
	}
	m.applyFilterTo(selected)
}

func (m *tuiModel) applyFilterTo(selected string) {
	m.shown = filterTUI(m.inv, m.query, m.status, m.category)
	m.shownCount = len(m.shown)
	rows := make([]table.Row, 0, len(m.shown))
	w := m.tableWidth()
	for _, t := range m.shown {
		stars := ""
		if f, ok := m.inv.facts(t); ok {
			stars = shortCount(f.Stars)
		}
		switch {
		case w >= 72:
			rows = append(rows, table.Row{t.Name, t.Status, t.Category, t.Purpose, stars})
		case w >= 48:
			rows = append(rows, table.Row{t.Name, t.Status, t.Purpose})
		default:
			rows = append(rows, table.Row{t.Name, t.Purpose})
		}
	}
	m.table.SetRows(rows)
	cursor := 0
	if selected != "" {
		for i, t := range m.shown {
			if t.Slug == selected {
				cursor = i
				break
			}
		}
	}
	if len(m.shown) == 0 {
		cursor = 0
		if m.detail {
			m.closeDetail()
		}
	}
	m.table.SetCursor(cursor)
}

func (m *tuiModel) View() tea.View {
	body := m.table.View()
	if m.detail {
		if m.layout().split {
			body = lipgloss.JoinHorizontal(lipgloss.Top, m.tableView(), m.detailView())
		} else {
			body = m.detailView()
		}
	}
	v := tea.NewView(strings.Join([]string{
		m.headerView(), m.filterView(), body, m.footerView(),
	}, "\n"))
	v.AltScreen = true
	return v
}

func (m *tuiModel) tableView() string {
	return m.table.View()
}

func (m *tuiModel) headerView() string {
	badge := lipgloss.NewStyle().Bold(true).Foreground(tuiPink).Render("[tools] tui")
	detail := fmt.Sprintf(" · %d of %d", m.shownCount, len(m.inv.Tools))
	if m.status != "" {
		detail += " · status=" + m.status
	}
	if m.category != "" {
		detail += " · category=" + m.category
	}
	line := badge + lipgloss.NewStyle().Foreground(tuiGray).Render(detail)
	return ansi.Truncate(line, m.frameWidth(), "…")
}

func (m *tuiModel) filterView() string {
	muted := lipgloss.NewStyle().Foreground(tuiGray)
	if m.filtering {
		return m.input.View()
	}
	if m.shownCount == 0 {
		return ansi.Truncate(lipgloss.NewStyle().Foreground(tuiRed).Render("nothing matches; esc clears"), m.frameWidth(), "…")
	}
	if m.query != "" {
		return ansi.Truncate(muted.Render("filter: "+m.query+"  (/ edits · esc clears)"), m.frameWidth(), "…")
	}
	return ansi.Truncate(muted.Render("filter: none  ·  / to search"), m.frameWidth(), "…")
}
