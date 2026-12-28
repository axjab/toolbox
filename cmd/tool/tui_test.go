package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestFilterTUI(t *testing.T) {
	inv := &Inventory{
		Tools: []*Tool{
			{
				Slug: "rustdesk", Name: "RustDesk", Repo: "rustdesk/rustdesk",
				Category: "remote-access", Status: "candidate", Purpose: "Self-hosted remote desktop",
				Decision: "Default pick.",
			},
			{
				Slug: "bloodshot", Name: "bloodshot", Repo: "anomalyco/bloodshot",
				Category: "misc", Status: "spotted", Purpose: "Code-first studio",
				Decision: "UNEXPLORED: to look at and judge later.", Note: "film idea for later",
			},
		},
		Facts: map[string]Facts{
			"rustdesk/rustdesk":   {Repo: "rustdesk/rustdesk", Stars: 137693},
			"anomalyco/bloodshot": {Repo: "anomalyco/bloodshot", Stars: 4145},
		},
	}
	cases := []struct {
		name     string
		query    string
		status   string
		category string
		want     []string
	}{
		{"unexplored in decision", "unexplored", "", "", []string{"bloodshot"}},
		{"note words", "film idea", "", "", []string{"bloodshot"}},
		{"purpose words", "remote desktop", "", "", []string{"rustdesk"}},
		{"status only ranks by status", "", "candidate", "", []string{"rustdesk"}},
		{"category only", "", "", "misc", []string{"bloodshot"}},
		{"no match", "zzzz", "", "", nil},
		{"all entries", "", "", "", []string{"rustdesk", "bloodshot"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := filterTUI(inv, tc.query, tc.status, tc.category)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d entries, want %d", len(got), len(tc.want))
			}
			for i, slug := range tc.want {
				if got[i].Slug != slug {
					t.Errorf("entry %d = %q, want %q", i, got[i].Slug, slug)
				}
			}
		})
	}
}

func TestTUIPlain(t *testing.T) {
	inv := &Inventory{
		Tools: []*Tool{{
			Slug: "bloodshot", Name: "bloodshot", Repo: "anomalyco/bloodshot",
			Category: "misc", Status: "spotted", Purpose: "A film studio",
			Decision: "UNEXPLORED: later.", Note: "check the price feed",
		}},
		Facts: map[string]Facts{
			"anomalyco/bloodshot": {Repo: "anomalyco/bloodshot", Stars: 4145},
		},
	}
	var b strings.Builder
	tuiPlain(&b, inv, inv.Tools)
	want := "bloodshot\tspotted\tmisc\t4.1k\thttps://github.com/anomalyco/bloodshot\tA film studio\tUNEXPLORED: later.\tcheck the price feed\n"
	if b.String() != want {
		t.Errorf("tuiPlain = %q, want %q", b.String(), want)
	}
	inv.Tools[0].Repo = ""
	inv.Tools[0].URL = "https://example.com/x"
	if got := toolLink(inv.Tools[0]); got != "https://example.com/x" {
		t.Errorf("toolLink(url) = %q", got)
	}
}

func TestTUIColumnsFit(t *testing.T) {
	for _, w := range []int{32, 40, 47, 48, 71, 72, 84} {
		cols := tuiColumns(w)
		total := 0
		for _, c := range cols {
			total += c.Width
		}
		if budget := w - 2*len(cols); total > budget {
			t.Errorf("width %d: columns total %d, budget %d", w, total, budget)
		}
	}
}

func TestNextTUIStatus(t *testing.T) {
	if got := nextTUIStatus(""); got != "using" {
		t.Errorf("next status from all = %q, want using", got)
	}
	if got := nextTUIStatus("rejected"); got != "" {
		t.Errorf("next status from rejected = %q, want all", got)
	}
}

func TestTUIResizeColumns(t *testing.T) {
	inv := &Inventory{
		Tools: []*Tool{{
			Slug: "rustdesk", Name: "RustDesk", Repo: "rustdesk/rustdesk",
			Category: "remote-access", Status: "candidate", Purpose: "Self-hosted remote desktop",
			Decision: "Default pick.",
		}},
	}
	m := newTUIModel(inv, "", "", "")
	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 24}, {Width: 80, Height: 24}, {Width: 32, Height: 10}} {
		if _, _ = m.Update(size); len(m.table.Rows()) != 1 {
			t.Fatalf("width %d: rows = %d, want 1", size.Width, len(m.table.Rows()))
		}
	}
	if got := len(m.table.Columns()); got != 2 {
		t.Errorf("narrow columns = %d, want 2", got)
	}
}
