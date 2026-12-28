package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	cases := map[string]string{
		"rustdesk/rustdesk":                           "rustdesk/rustdesk",
		"https://github.com/LewisOrton/tailremote":    "LewisOrton/tailremote",
		"github.com/a/b.git":                          "a/b",
		"https://github.com/a/b/tree/main/docs?x=1#y": "a/b",
		"https://www.github.com/sigoden/dufs#readme":  "sigoden/dufs",
		"https://example.com/a/b":                     "",
		"fast":                                        "",
		"../etc":                                      "",
	}
	for in, want := range cases {
		got, ok := parseRepo(in)
		if got != want || ok != (want != "") {
			t.Errorf("parseRepo(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"🤯 LobeHub - Super-Agents":              "LobeHub - Super-Agents",
		":partly_sunny: The right way to check": "The right way to check",
		"  ⌥ Coding   agent ":                   "Coding agent",
		"":                                      "",
	}
	for in, want := range cases {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q; want %q", in, got, want)
		}
	}
	long := strings.Repeat("word ", 60)
	if got := cleanText(long); len([]rune(got)) > 161 || !strings.HasSuffix(got, "…") {
		t.Errorf("cleanText did not shorten: %q", got)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"llama.cpp": "llama-cpp", "BB_Launcher": "bb-launcher", "--x--": "x"} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestParseArgs(t *testing.T) {
	a, err := parseArgs([]string{"x/y", "fast", "remote", "-c", "remote-access", "--source=trendshift", "--all"},
		[]string{"c", "source"}, []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(a.pos, " ") != "x/y fast remote" || a.vals["c"] != "remote-access" || a.vals["source"] != "trendshift" || !a.bools["all"] {
		t.Errorf("parseArgs = %+v", a)
	}
	if _, err := parseArgs([]string{"--nope"}, nil, nil); err == nil {
		t.Error("unknown flag accepted")
	}
}

func TestParseTrendshift(t *testing.T) {
	ld := `<script type="application/ld+json">{"@type":"ItemList","itemListElement":[{"item":{"name":"yetone/alma",
"description":"GUI client for herdr","programmingLanguage":"Go","dateCreated":"2026-12-24T22:29:12Z","keywords":["AI agent"]}}]}</script>`
	items := parseTrendshift(ld)
	if len(items) != 1 || items[0].Repo != "yetone/alma" || items[0].Created != "2026-12-24" || items[0].Keywords[0] != "AI agent" {
		t.Errorf("JSON-LD: %+v", items)
	}
	links := `<a href="/repositories/1">a/b<span></span></a><a href="/repositories/1">a/b</a><a href="/repositories/2">c/d</a>`
	items = parseTrendshift(links)
	if len(items) != 2 || items[0].Repo != "a/b" || items[1].Repo != "c/d" {
		t.Errorf("links: %+v", items)
	}
}

func TestAnchorAndCount(t *testing.T) {
	if got := anchor("Auth, secrets and security"); got != "auth-secrets-and-security" {
		t.Errorf("anchor = %q", got)
	}
	for n, want := range map[int]string{999: "999", 1234: "1.2k", 137693: "138k"} {
		if got := shortCount(n); got != want {
			t.Errorf("shortCount(%d) = %q; want %q", n, got, want)
		}
	}
}

// TestInventory runs load, validate, find and render on a small fixture.
func TestInventory(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		full := filepath.Join(root, path)
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("categories.toml", `[[category]]
slug = "remote-access"
title = "Remote access"
about = "Reaching machines."
keywords = ["remote desktop"]
[[category]]
slug = "misc"
title = "Unsorted"
about = "x"
keywords = []
`)
	write("tools/rustdesk.toml", `name = "RustDesk"
repo = "rustdesk/rustdesk"
category = "remote-access"
status = "candidate"
purpose = "Self-hosted remote desktop control"
decision = "Most popular | self-hostable"
note = "try over Tailscale"
added = "2026-12-26"
`)
	write("tools/bad.toml", `name = "Bad"
url = "ftp://x"
category = "nope"
status = "maybe"
purpose = "p"
decision = "d"
added = "26-12-2026"
colour = "red"
`)
	write("data/facts.json", `{"rustdesk/rustdesk": {"repo": "rustdesk/rustdesk", "stars": 137693, "license": "AGPL-3.0", "fetched": "2026-12-26"}}`)
	write("README.md", "intro\n"+beginMarker+"\nold\n"+endMarker+"\ntail\n")
	t.Setenv("TOOLS_DIR", root)

	inv, err := load()
	if err != nil {
		t.Fatal(err)
	}
	bad := inv.lookupSlug("bad")
	errs := strings.Join(inv.validate(bad), "\n")
	for _, want := range []string{"unknown key", "url", "unknown category", "unknown status", "added"} {
		if !strings.Contains(errs, want) {
			t.Errorf("validate missed %q in:\n%s", want, errs)
		}
	}
	if errs := inv.validate(inv.lookupSlug("rustdesk")); len(errs) > 0 {
		t.Errorf("valid entry rejected: %v", errs)
	}
	if hits := inv.find([]string{"fast", "remote", "desktop", "control"}, "", ""); len(hits) == 0 || hits[0].tool.Slug != "rustdesk" {
		t.Errorf("find did not rank rustdesk first: %+v", hits)
	}
	if hits := inv.find([]string{"tailscale"}, "", ""); len(hits) == 0 || hits[0].tool.Slug != "rustdesk" {
		t.Errorf("find did not search the note: %+v", hits)
	}
	if got := inv.inferCategory("x", "A fast remote desktop", nil); got != "remote-access" {
		t.Errorf("inferCategory = %q", got)
	}
	inv.Tools = inv.Tools[1:] // drop "bad" before rendering
	out, err := inv.renderInto("intro\n" + beginMarker + "\nold\n" + endMarker + "\ntail\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"intro\n", "tail\n", "[RustDesk](https://github.com/rustdesk/rustdesk)", `Most popular \| self-hostable`, "try over Tailscale", "★138k · AGPL-3.0"} {
		if !strings.Contains(out, want) {
			t.Errorf("render is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "old") {
		t.Error("render kept the old inventory")
	}
}
