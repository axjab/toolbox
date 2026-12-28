package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func tuiKey(code rune) tea.KeyPressMsg {
	text := ""
	if code >= 32 && code < 127 {
		text = string(code)
	}
	return tea.KeyPressMsg{Code: code, Text: text}
}

func sendTUIKey(m *tuiModel, code rune) tea.Cmd {
	_, cmd := m.Update(tuiKey(code))
	return cmd
}

func detailFixture(t *testing.T, note string) (*Inventory, *Tool) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	readme := "# test\n\n" + beginMarker + "\n" + endMarker + "\n"
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := &Tool{
		Slug: "rustdesk", Name: "RustDesk", Repo: "rustdesk/rustdesk",
		Category: "remote-access", Status: "candidate",
		Purpose:  "Self-hosted remote desktop control, with a long purpose for wrapping",
		Decision: strings.Repeat("Default remote desktop pick. ", 12),
		Note:     note, Source: "github-star", Added: "2026-12-26",
	}
	inv := &Inventory{
		Root:  root,
		Tools: []*Tool{tool},
		Cats: []Category{{
			Slug: "remote-access", Title: "Remote access", About: "Reaching machines.",
		}},
		Facts: map[string]Facts{
			"rustdesk/rustdesk": {
				Repo: "rustdesk/rustdesk", Stars: 137693, License: "AGPL-3.0",
				Language: "Rust", Description: "Remote desktop software",
				Topics: []string{"remote-desktop", "rust"}, Pushed: "2026-12-20",
			},
		},
	}
	if err := inv.save(tool); err != nil {
		t.Fatal(err)
	}
	if err := inv.writeReadme(); err != nil {
		t.Fatal(err)
	}
	return inv, tool
}

func TestTUIDetailLayout(t *testing.T) {
	cases := []struct {
		width, height int
		detail        bool
		wantWidth     int
		wantTable     int
		wantDetail    int
		wantSplit     bool
	}{
		{120, 24, false, 84, 84, 0, false},
		{80, 24, true, 80, 80, 80, false},
		{100, 24, true, 100, 40, 60, true},
		{120, 30, true, 120, 48, 72, true},
		{200, 30, true, 140, 56, 84, true},
	}
	for _, tc := range cases {
		l := tuiDetailLayout(tc.width, tc.height, tc.detail)
		if l.width != tc.wantWidth || l.tableW != tc.wantTable ||
			l.detailW != tc.wantDetail || l.split != tc.wantSplit {
			t.Errorf("(%d,%d,%v) = %+v", tc.width, tc.height, tc.detail, l)
		}
		if l.contentHeight != tc.height-3 {
			t.Errorf("contentHeight = %d, want %d", l.contentHeight, tc.height-3)
		}
		if l.split && l.tableW+l.detailW != l.width {
			t.Errorf("split widths %d+%d != %d", l.tableW, l.detailW, l.width)
		}
		if l.tableW > 0 {
			cols := tuiColumns(l.tableW)
			total := 0
			for _, c := range cols {
				total += c.Width
			}
			if budget := l.tableW - 2*len(cols); total > budget {
				t.Errorf("width %d: columns total %d, budget %d", l.tableW, total, budget)
			}
		}
	}
}

func TestTUIViewFitsLayout(t *testing.T) {
	inv, _ := detailFixture(t, "try over Tailscale")
	for _, tc := range []struct {
		width, height int
		split         bool
	}{
		{80, 24, false},
		{120, 30, true},
	} {
		m := newTUIModel(inv, "", "", "")
		m.Update(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
		m.openDetail()
		l := m.layout()
		if l.split != tc.split {
			t.Fatalf("width %d: split = %v, want %v", tc.width, l.split, tc.split)
		}
		detail := m.detailView()
		if got := lipgloss.Width(detail); got != l.detailW {
			t.Errorf("width %d: detail width = %d, want %d", tc.width, got, l.detailW)
		}
		if got := lipgloss.Height(detail); got != l.contentHeight {
			t.Errorf("width %d: detail height = %d, want %d", tc.width, got, l.contentHeight)
		}
		content := m.View().Content
		lines := strings.Split(content, "\n")
		if len(lines) > tc.height {
			t.Errorf("width %d: rendered %d lines, want <= %d", tc.width, len(lines), tc.height)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > tc.width {
				t.Errorf("width %d: line %d is %d wide", tc.width, i, w)
			}
		}
		sendTUIKey(m, 'e')
		content = m.View().Content
		lines = strings.Split(content, "\n")
		if len(lines) > tc.height {
			t.Errorf("width %d editing: rendered %d lines, want <= %d", tc.width, len(lines), tc.height)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > tc.width {
				t.Errorf("width %d editing: line %d is %d wide", tc.width, i, w)
			}
		}
		if !strings.Contains(content, "check the price feed") && !strings.Contains(content, "try over Tailscale") && !strings.Contains(content, "press e") {
			t.Errorf("width %d editing: note line missing", tc.width)
		}
	}
}

func TestTUIDetailKeysAndNoteEditing(t *testing.T) {
	inv, tool := detailFixture(t, "")
	m := newTUIModel(inv, "", "", "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

	// enter opens details instead of quitting or printing the URL.
	sendTUIKey(m, tea.KeyEnter)
	if !m.detail {
		t.Fatal("enter did not open detail view")
	}
	if m.chosen != "" {
		t.Fatalf("enter set chosen = %q", m.chosen)
	}

	// e enters inline editing prefilled with the current note.
	sendTUIKey(m, 'e')
	if !m.editing || !m.noteInput.Focused() {
		t.Fatal("e did not focus the note input")
	}
	m.noteInput.SetValue("  check the price feed  ")
	sendTUIKey(m, tea.KeyEnter)
	if m.editing {
		t.Fatal("enter did not finish editing")
	}
	if tool.Note != "check the price feed" {
		t.Errorf("note = %q, want trimmed value", tool.Note)
	}
	raw, err := os.ReadFile(filepath.Join(inv.Root, "tools", "rustdesk.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `note = "check the price feed"`) {
		t.Errorf("tool file did not save note:\n%s", raw)
	}
	readme, err := os.ReadFile(filepath.Join(inv.Root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "check the price feed") {
		t.Errorf("README did not regenerate with note:\n%s", readme)
	}
	if m.statusMsg == "" || m.statusErr {
		t.Errorf("save status = %q err=%v", m.statusMsg, m.statusErr)
	}

	// esc cancels an edit without touching disk.
	sendTUIKey(m, 'e')
	m.noteInput.SetValue("discard me")
	sendTUIKey(m, tea.KeyEsc)
	if m.editing {
		t.Fatal("esc did not stop editing")
	}
	if tool.Note != "check the price feed" {
		t.Errorf("cancelled edit changed note to %q", tool.Note)
	}
	raw, _ = os.ReadFile(filepath.Join(inv.Root, "tools", "rustdesk.toml"))
	if strings.Contains(string(raw), "discard me") {
		t.Errorf("cancelled edit reached disk:\n%s", raw)
	}

	// Saving an empty note clears it.
	sendTUIKey(m, 'e')
	m.noteInput.SetValue("   ")
	sendTUIKey(m, tea.KeyEnter)
	if tool.Note != "" {
		t.Errorf("cleared note = %q, want empty", tool.Note)
	}
	raw, _ = os.ReadFile(filepath.Join(inv.Root, "tools", "rustdesk.toml"))
	if !strings.Contains(string(raw), `note = ""`) {
		t.Errorf("tool file did not clear note:\n%s", raw)
	}
}

func TestTUIEditShortcutAndOpenURL(t *testing.T) {
	inv, _ := detailFixture(t, "")
	m := newTUIModel(inv, "", "", "")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// e from the table opens details and starts editing directly.
	sendTUIKey(m, 'e')
	if !m.detail || !m.editing {
		t.Errorf("e from table: detail=%v editing=%v", m.detail, m.editing)
	}
	sendTUIKey(m, tea.KeyEsc)
	m.detail, m.editing = false, false
	m.resize()

	cmd := sendTUIKey(m, 'o')
	if m.chosen != "https://github.com/rustdesk/rustdesk" {
		t.Errorf("o chosen = %q", m.chosen)
	}
	if cmd == nil {
		t.Error("o did not return the quit command")
	}
}

func TestTUIResizePreservesSelection(t *testing.T) {
	inv := &Inventory{
		Tools: []*Tool{
			{Slug: "a", Name: "A", Repo: "o/a", Category: "misc", Status: "spotted", Purpose: "a", Decision: "d", Note: ""},
			{Slug: "b", Name: "B", Repo: "o/b", Category: "misc", Status: "spotted", Purpose: "b", Decision: "d", Note: ""},
			{Slug: "c", Name: "C", Repo: "o/c", Category: "misc", Status: "spotted", Purpose: "c", Decision: "d", Note: ""},
		},
		Facts: map[string]Facts{},
	}
	m := newTUIModel(inv, "", "", "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.table.SetCursor(2)
	if got := m.selectedTool().Slug; got != "c" {
		t.Fatalf("selected = %q, want c", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.selectedTool().Slug; got != "c" {
		t.Errorf("after resize selected = %q, want c", got)
	}
}

func TestTUIDetailScroll(t *testing.T) {
	inv, _ := detailFixture(t, "note")
	m := newTUIModel(inv, "", "", "")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	m.openDetail()
	lines, noteLine := m.detailLines(m.selectedTool(), m.detailInnerWidth())
	if len(lines) <= m.detailInnerHeight() {
		t.Fatalf("fixture detail too short to scroll: %d lines, height %d", len(lines), m.detailInnerHeight())
	}
	if noteLine >= len(lines) {
		t.Fatalf("note line %d out of range %d", noteLine, len(lines))
	}
	sendTUIKey(m, 'e')
	if m.detailScroll != 0 && m.detailScroll > noteLine {
		t.Errorf("note line not brought into view: scroll=%d noteLine=%d", m.detailScroll, noteLine)
	}
	m.stopEditing()
	m.detailScroll = 0
	m.scrollDetail(3)
	if m.detailScroll == 0 {
		t.Error("scrollDetail did not move the offset")
	}
	before := m.detailScroll
	m.scrollDetail(-1)
	if m.detailScroll != before-1 {
		t.Errorf("scrollDetail(-1): %d -> %d", before, m.detailScroll)
	}
}
