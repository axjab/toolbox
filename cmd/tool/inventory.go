package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// Tool is one inventory entry, stored as tools/<slug>.toml. Judgement lives
// here; facts read from GitHub live in data/facts.json.
type Tool struct {
	Slug     string   `toml:"-"`
	Name     string   `toml:"name"`
	Repo     string   `toml:"repo,omitempty"`
	URL      string   `toml:"url,omitempty"`
	Category string   `toml:"category"`
	Status   string   `toml:"status"`
	Purpose  string   `toml:"purpose"`
	Decision string   `toml:"decision"`
	Note     string   `toml:"note"`
	Decided  string   `toml:"decided,omitempty"`
	Record   string   `toml:"record,omitempty"`
	Tags     []string `toml:"tags,omitempty"`
	Source   string   `toml:"source,omitempty"`
	Added    string   `toml:"added"`
}

// Category groups tools in the README; keywords drive the guess on capture.
type Category struct {
	Slug     string   `toml:"slug"`
	Title    string   `toml:"title"`
	About    string   `toml:"about"`
	Keywords []string `toml:"keywords"`
}

// Facts are what GitHub says about a repo, refreshed by `tool refresh`.
type Facts struct {
	Repo        string   `json:"repo"`
	Description string   `json:"description,omitempty"`
	Stars       int      `json:"stars"`
	License     string   `json:"license,omitempty"`
	Language    string   `json:"language,omitempty"`
	Topics      []string `json:"topics,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Pushed      string   `json:"pushed,omitempty"`
	Archived    bool     `json:"archived,omitempty"`
	Fetched     string   `json:"fetched"`
}

// Statuses in the order the README lists them.
var statuses = []struct{ Name, Means string }{
	{"using", "in use now"},
	{"planned", "chosen, not set up yet"},
	{"candidate", "the pick to try when the need comes up"},
	{"spotted", "captured, not evaluated"},
	{"retired", "used before, replaced"},
	{"rejected", "evaluated and turned down"},
}

// decidedStatuses are the ones that record a decision made on a date.
var decidedStatuses = map[string]bool{"using": true, "planned": true, "retired": true, "rejected": true}

func statusRank(s string) int {
	for i, st := range statuses {
		if st.Name == s {
			return i
		}
	}
	return len(statuses)
}

type Inventory struct {
	Root  string
	Tools []*Tool
	Cats  []Category
	Facts map[string]Facts // keyed by lower-case owner/repo
	meta  map[string]toml.MetaData
}

var (
	repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// findRoot uses $TOOLS_DIR (set by bin/tool), or the nearest directory up
// from here that holds categories.toml.
func findRoot() (string, error) {
	if d := os.Getenv("TOOLS_DIR"); d != "" {
		return d, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "categories.toml")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no categories.toml here or above; run bin/tool from the inventory repository")
		}
		dir = parent
	}
}

func load() (*Inventory, error) {
	root, err := findRoot()
	if err != nil {
		return nil, err
	}
	inv := &Inventory{Root: root, Facts: map[string]Facts{}, meta: map[string]toml.MetaData{}}
	var cf struct {
		Category []Category `toml:"category"`
	}
	if _, err := toml.DecodeFile(filepath.Join(root, "categories.toml"), &cf); err != nil {
		return nil, fmt.Errorf("categories.toml: %w", err)
	}
	inv.Cats = cf.Category
	files, _ := filepath.Glob(filepath.Join(root, "tools", "*.toml"))
	sort.Strings(files)
	for _, f := range files {
		t := &Tool{Slug: strings.TrimSuffix(filepath.Base(f), ".toml")}
		md, err := toml.DecodeFile(f, t)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel(root, f), err)
		}
		inv.meta[t.Slug] = md
		inv.Tools = append(inv.Tools, t)
	}
	data, err := os.ReadFile(inv.factsPath())
	if err == nil {
		if err := json.Unmarshal(data, &inv.Facts); err != nil {
			return nil, fmt.Errorf("data/facts.json: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return inv, nil
}

func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil {
		return r
	}
	return path
}

func (inv *Inventory) factsPath() string { return filepath.Join(inv.Root, "data", "facts.json") }
func (inv *Inventory) toolPath(slug string) string {
	return filepath.Join(inv.Root, "tools", slug+".toml")
}

func (inv *Inventory) category(slug string) *Category {
	for i := range inv.Cats {
		if inv.Cats[i].Slug == slug {
			return &inv.Cats[i]
		}
	}
	return nil
}

func (inv *Inventory) facts(t *Tool) (Facts, bool) {
	if t.Repo == "" {
		return Facts{}, false
	}
	f, ok := inv.Facts[strings.ToLower(t.Repo)]
	return f, ok
}

// byRepo finds the entry for a GitHub repo, ignoring case.
func (inv *Inventory) byRepo(repo string) *Tool {
	for _, t := range inv.Tools {
		if t.Repo != "" && strings.EqualFold(t.Repo, repo) {
			return t
		}
	}
	return nil
}

// lookup finds an entry by slug, owner/repo or name.
func (inv *Inventory) lookup(id string) *Tool {
	if r, ok := parseRepo(id); ok {
		if t := inv.byRepo(r); t != nil {
			return t
		}
	}
	for _, t := range inv.Tools {
		if t.Slug == id || strings.EqualFold(t.Name, id) || (t.URL != "" && t.URL == id) {
			return t
		}
	}
	return nil
}

func (inv *Inventory) save(t *Tool) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(t); err != nil {
		return err
	}
	return os.WriteFile(inv.toolPath(t.Slug), buf.Bytes(), 0o644)
}

func (inv *Inventory) saveFacts() error {
	data, err := json.MarshalIndent(inv.Facts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(inv.factsPath(), append(data, '\n'), 0o644)
}

// newSlug names a new entry after its repo or name, prefixed by the owner
// when that name is taken.
func (inv *Inventory) newSlug(name, owner string) string {
	slug := slugify(name)
	if inv.lookupSlug(slug) == nil {
		return slug
	}
	if owner != "" {
		if s := slugify(owner + "-" + name); inv.lookupSlug(s) == nil {
			return s
		}
	}
	for i := 2; ; i++ {
		if s := fmt.Sprintf("%s-%d", slug, i); inv.lookupSlug(s) == nil {
			return s
		}
	}
}

func (inv *Inventory) lookupSlug(slug string) *Tool {
	for _, t := range inv.Tools {
		if t.Slug == slug {
			return t
		}
	}
	return nil
}

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// parseRepo accepts owner/repo or a github.com URL.
func parseRepo(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://", "www."} {
		s = strings.TrimPrefix(s, p)
	}
	if rest, ok := strings.CutPrefix(s, "github.com/"); ok {
		parts := strings.Split(rest, "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return "", false
		}
		name := strings.TrimSuffix(strings.SplitN(strings.SplitN(parts[1], "#", 2)[0], "?", 2)[0], ".git")
		s = parts[0] + "/" + name
	}
	if repoRe.MatchString(s) && !strings.Contains(s, "..") {
		return s, true
	}
	return "", false
}

var emojiCode = regexp.MustCompile(`:[a-z0-9_+-]+:`)

// cleanText turns a GitHub description into a plain one-line purpose:
// no emoji, no :codes:, no leading punctuation, at most 160 characters.
func cleanText(s string) string {
	s = emojiCode.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		if unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) || unicode.Is(unicode.Cs, r) ||
			r == '‍' || (r >= '︀' && r <= '️') {
			continue
		}
		b.WriteRune(r)
	}
	s = strings.Join(strings.Fields(b.String()), " ")
	s = strings.TrimLeft(s, " -–—:|·.,")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 160 {
		cut := string(r[:160])
		if i := strings.LastIndex(cut, " "); i > 100 {
			cut = cut[:i]
		}
		s = strings.TrimRight(cut, " ,;:-") + "…"
	}
	return s
}

// inferCategory scores each category's keywords against the name,
// description and topics; topics count double. No hit gives "misc".
func (inv *Inventory) inferCategory(name, description string, topics []string) string {
	text := " " + strings.ToLower(name+" "+description) + " "
	topicSet := map[string]bool{}
	for _, t := range topics {
		topicSet[strings.ToLower(t)] = true
	}
	best, bestScore := "misc", 0
	for _, c := range inv.Cats {
		score := 0
		for _, kw := range c.Keywords {
			kw = strings.ToLower(kw)
			if strings.Contains(text, kw) {
				score++
			}
			if topicSet[strings.ReplaceAll(kw, " ", "-")] {
				score += 2
			}
		}
		if score > bestScore {
			best, bestScore = c.Slug, score
		}
	}
	return best
}

// validate returns every problem with one entry.
func (inv *Inventory) validate(t *Tool) []string {
	var errs []string
	add := func(format string, a ...any) {
		errs = append(errs, fmt.Sprintf("tools/%s.toml: ", t.Slug)+fmt.Sprintf(format, a...))
	}
	if md, ok := inv.meta[t.Slug]; ok {
		for _, k := range md.Undecoded() {
			add("unknown key %q", k.String())
		}
	}
	if slugify(t.Slug) != t.Slug {
		add("file name must be lower-case words joined by dashes")
	}
	for _, f := range []struct{ name, val string }{
		{"name", t.Name}, {"category", t.Category}, {"status", t.Status},
		{"purpose", t.Purpose}, {"decision", t.Decision}, {"added", t.Added},
	} {
		if strings.TrimSpace(f.val) == "" {
			add("%s is required", f.name)
		}
	}
	if t.Repo == "" && t.URL == "" {
		add("needs a repo (owner/name) or a url")
	}
	if t.Repo != "" && !repoRe.MatchString(t.Repo) {
		add("repo %q is not owner/name", t.Repo)
	}
	if t.URL != "" && !strings.HasPrefix(t.URL, "https://") && !strings.HasPrefix(t.URL, "http://") {
		add("url %q must start with https://", t.URL)
	}
	if t.Category != "" && inv.category(t.Category) == nil {
		add("unknown category %q (see categories.toml)", t.Category)
	}
	if t.Status != "" && statusRank(t.Status) == len(statuses) {
		add("unknown status %q", t.Status)
	}
	for _, d := range []struct{ name, val string }{{"added", t.Added}, {"decided", t.Decided}} {
		if d.val != "" && !dateRe.MatchString(d.val) {
			add("%s %q is not YYYY-MM-DD", d.name, d.val)
		}
	}
	if strings.ContainsAny(t.Purpose+t.Decision+t.Note, "\n") {
		add("purpose, decision and note must be one line")
	}
	return errs
}
