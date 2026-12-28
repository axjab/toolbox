package main

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	tuiMinWidth       = 32
	tuiMaxTableWidth  = 84
	tuiMaxFrameWidth  = 140
	tuiDetailSplitMin = 100
	tuiDetailLabelW   = 9 // widest label ("decision") plus one space
)

type tuiLayout struct {
	width         int
	tableW        int
	detailW       int
	contentHeight int
	split         bool
}

// tuiDetailLayout computes frame and panel sizes. The table stays capped at 84
// columns; an open detail pane uses the full width up to 140, split 2:3
// (table:detail) on terminals at least 100 columns wide, and full width below.
func tuiDetailLayout(termW, termH int, detail bool) tuiLayout {
	if termW < tuiMinWidth {
		termW = tuiMinWidth
	}
	contentH := termH - 3 // header, filter line and footer/help line
	if contentH < 3 {
		contentH = 3
	}
	if !detail {
		w := termW
		if w > tuiMaxTableWidth {
			w = tuiMaxTableWidth
		}
		return tuiLayout{width: w, tableW: w, contentHeight: contentH}
	}
	frameW := termW
	if frameW > tuiMaxFrameWidth {
		frameW = tuiMaxFrameWidth
	}
	l := tuiLayout{width: frameW, contentHeight: contentH}
	if termW >= tuiDetailSplitMin {
		l.split = true
		l.tableW = frameW * 2 / 5
		l.detailW = frameW - l.tableW
	} else {
		l.tableW = frameW
		l.detailW = frameW
	}
	return l
}

func (m *tuiModel) layout() tuiLayout {
	return tuiDetailLayout(m.width, m.height, m.detail)
}

// frameWidth is the width of the header, filter line and footer.
func (m *tuiModel) frameWidth() int {
	return m.layout().width
}

// tableWidth is the width given to the table component (hidden when detail
// replaces it on narrow terminals).
func (m *tuiModel) tableWidth() int {
	l := m.layout()
	if m.detail && l.split {
		return l.tableW
	}
	return l.width
}

func (m *tuiModel) detailInnerWidth() int {
	l := m.layout()
	return max(1, l.detailW-4) // -2 borders, -2 horizontal padding
}

func (m *tuiModel) detailInnerHeight() int {
	l := m.layout()
	return max(1, l.contentHeight-2) // -2 borders
}

func (m *tuiModel) selectedTool() *Tool {
	i := m.table.Cursor()
	if i >= 0 && i < len(m.shown) {
		return m.shown[i]
	}
	return nil
}

func (m *tuiModel) openDetail() {
	if m.selectedTool() == nil {
		return
	}
	m.detail = true
	m.detailScroll = 0
	m.resize()
}

func (m *tuiModel) closeDetail() {
	m.editing = false
	m.noteInput.Blur()
	m.detail = false
	m.detailScroll = 0
	m.resize()
}

func (m *tuiModel) resizeNoteInput() {
	// textinput renders one cursor cell beyond Width; leave one column for it.
	w := m.detailInnerWidth() - tuiDetailLabelW - 1
	if w < 4 {
		w = 4
	}
	m.noteInput.SetWidth(w)
}

func (m *tuiModel) startEditing() tea.Cmd {
	t := m.selectedTool()
	if t == nil {
		return nil
	}
	m.detail = true
	m.editing = true
	m.statusMsg, m.statusErr = "", false
	m.noteInput.SetValue(t.Note)
	m.noteInput.CursorEnd()
	m.resizeNoteInput()
	lines, noteLine := m.detailLines(t, m.detailInnerWidth())
	m.ensureDetailLine(noteLine, len(lines))
	return m.noteInput.Focus()
}

func (m *tuiModel) stopEditing() {
	m.editing = false
	m.noteInput.Blur()
}

// saveNote writes the edited note to the entry file and regenerates README.
func (m *tuiModel) saveNote() tea.Cmd {
	t := m.selectedTool()
	if t == nil {
		m.stopEditing()
		return nil
	}
	value := strings.TrimSpace(m.noteInput.Value())
	old := t.Note
	t.Note = value
	if err := m.inv.save(t); err != nil {
		t.Note = old
		m.statusMsg = "save failed: " + err.Error()
		m.statusErr = true
		return nil
	}
	if err := m.inv.writeReadme(); err != nil {
		m.statusMsg = "note saved, README failed: " + err.Error()
		m.statusErr = true
	} else {
		m.statusMsg = fmt.Sprintf("saved note for %s", t.Slug)
		m.statusErr = false
	}
	m.stopEditing()
	m.applyFilter()
	return nil
}

func (m *tuiModel) detailPage() int {
	return max(1, m.detailInnerHeight()-1)
}

func (m *tuiModel) scrollDetail(delta int) {
	t := m.selectedTool()
	if t == nil {
		return
	}
	lines, _ := m.detailLines(t, m.detailInnerWidth())
	maxOff := max(0, len(lines)-m.detailInnerHeight())
	m.detailScroll = clampTUI(m.detailScroll+delta, 0, maxOff)
}

func (m *tuiModel) ensureDetailLine(line int, total int) {
	h := m.detailInnerHeight()
	maxOff := max(0, total-h)
	if line < m.detailScroll {
		m.detailScroll = line
	}
	if line >= m.detailScroll+h {
		m.detailScroll = line - h + 1
	}
	m.detailScroll = clampTUI(m.detailScroll, 0, maxOff)
}

func clampTUI(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

type tuiHelp []key.Binding

func (h tuiHelp) ShortHelp() []key.Binding  { return h }
func (h tuiHelp) FullHelp() [][]key.Binding { return [][]key.Binding{h} }

func (m *tuiModel) helpBindings() tuiHelp {
	if m.editing {
		return tuiHelp{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "save")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
			key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
		}
	}
	if m.detail {
		return tuiHelp{m.keys.Up, m.keys.Down, m.keys.Edit, m.keys.Open, m.keys.Detail, m.keys.Scroll, m.keys.Quit}
	}
	return tuiHelp{m.keys.Up, m.keys.Down, m.keys.Filter, m.keys.CycleStatus, m.keys.Detail, m.keys.Edit, m.keys.Open, m.keys.Quit}
}

func (m *tuiModel) footerView() string {
	if m.statusMsg != "" {
		color := tuiMint
		if m.statusErr {
			color = tuiRed
		}
		return ansi.Truncate(lipgloss.NewStyle().Foreground(color).Render(m.statusMsg), m.frameWidth(), "…")
	}
	return m.help.View(m.helpBindings())
}

func (m *tuiModel) detailView() string {
	t := m.selectedTool()
	l := m.layout()
	innerW := m.detailInnerWidth()
	innerH := m.detailInnerHeight()
	lines := []string{}
	if t != nil {
		lines, _ = m.detailLines(t, innerW)
	}
	maxOff := max(0, len(lines)-innerH)
	offset := clampTUI(m.detailScroll, 0, maxOff)
	visible := make([]string, 0, innerH)
	for i := range innerH {
		line := ""
		if idx := offset + i; idx < len(lines) {
			line = ansi.Truncate(lines[idx], innerW, "…")
		}
		visible = append(visible, line)
	}
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(tuiPurple).
		Padding(0, 1).
		Width(l.detailW)
	return style.Render(strings.Join(visible, "\n"))
}

// detailLines builds the scrollable detail text. It returns the index of the
// note field so starting an edit can scroll it into view.
func (m *tuiModel) detailLines(t *Tool, width int) ([]string, int) {
	lines := make([]string, 0, 24)
	title := lipgloss.NewStyle().Bold(true).Foreground(tuiPink).
		Render(ansi.Truncate(t.Name, width, "…"))
	lines = append(lines, title)
	lines = append(lines, detailField("status", t.Status+" · "+t.Category, width)...)
	lines = append(lines, detailField("link", toolLink(t), width)...)
	lines = append(lines, detailField("purpose", t.Purpose, width)...)
	lines = append(lines, detailField("decision", t.Decision, width)...)
	noteLine := len(lines)
	if m.editing {
		lines = append(lines, m.noteEditLine(width))
	} else if t.Note == "" {
		lines = append(lines, detailField("note", "—  (press e to edit)", width)...)
	} else {
		lines = append(lines, detailField("note", t.Note, width)...)
	}
	if f, ok := m.inv.facts(t); ok {
		parts := []string{"★" + shortCount(f.Stars)}
		if f.License != "" {
			parts = append(parts, f.License)
		}
		if f.Language != "" {
			parts = append(parts, f.Language)
		}
		if f.Pushed != "" {
			parts = append(parts, "pushed "+f.Pushed)
		}
		if f.Archived {
			parts = append(parts, "archived")
		}
		lines = append(lines, detailField("github", strings.Join(parts, " · "), width)...)
		if f.Description != "" {
			lines = append(lines, detailField("about", f.Description, width)...)
		}
		if len(f.Topics) > 0 {
			lines = append(lines, detailField("topics", strings.Join(f.Topics, ", "), width)...)
		}
		if f.Homepage != "" {
			lines = append(lines, detailField("web", f.Homepage, width)...)
		}
	}
	var meta []string
	if t.Source != "" {
		meta = append(meta, "source "+t.Source)
	}
	if t.Added != "" {
		meta = append(meta, "added "+t.Added)
	}
	if t.Decided != "" {
		meta = append(meta, "decided "+t.Decided)
	}
	if len(t.Tags) > 0 {
		meta = append(meta, "tags "+strings.Join(t.Tags, ", "))
	}
	if len(meta) > 0 {
		lines = append(lines, detailField("meta", strings.Join(meta, " · "), width)...)
	}
	if t.Record != "" {
		lines = append(lines, detailField("record", t.Record, width)...)
	}
	return lines, noteLine
}

func (m *tuiModel) noteEditLine(width int) string {
	pad := strings.Repeat(" ", max(0, tuiDetailLabelW-len("note")))
	label := lipgloss.NewStyle().Foreground(tuiPink).Bold(true).Render("note")
	value := ansi.Truncate(m.noteInput.View(), max(1, width-tuiDetailLabelW), "…")
	return label + pad + value
}

func detailField(label, value string, width int) []string {
	if strings.TrimSpace(value) == "" {
		value = "—"
	}
	labelW := tuiDetailLabelW
	valueW := max(4, width-labelW)
	wrapped := strings.Split(ansi.Wrap(value, valueW, " "), "\n")
	out := make([]string, 0, len(wrapped))
	labelStyle := lipgloss.NewStyle().Foreground(tuiPink).Bold(true)
	for i, line := range wrapped {
		line = ansi.Truncate(line, valueW, "…")
		if i == 0 {
			pad := labelW - len(label)
			if pad < 0 {
				pad = 0
			}
			out = append(out, labelStyle.Render(label)+strings.Repeat(" ", pad)+line)
		} else {
			out = append(out, strings.Repeat(" ", labelW)+line)
		}
	}
	return out
}
