package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
)

func cmdAdd(raw []string) error {
	a, err := parseArgs(raw, []string{"c", "category", "s", "status", "d", "decision", "n", "name",
		"t", "tags", "source", "decided", "record", "p", "purpose"}, nil)
	if err != nil {
		return err
	}
	var targets, note []string
	for i, w := range a.pos {
		if looksLikeTarget(w) && len(note) == 0 {
			targets = append(targets, a.pos[i])
		} else {
			note = append(note, w)
		}
	}
	if len(targets) == 0 {
		return errors.New("usage: tool add <url|owner/repo>... [purpose words] (see `tool help`)")
	}
	purpose := strings.TrimSpace(strings.Join(note, " "))
	if p := a.first("p", "purpose"); p != "" {
		purpose = p
	}
	if len(targets) > 1 && (purpose != "" || a.first("n", "name") != "") {
		return errors.New("a purpose or name goes with one target at a time")
	}
	inv, err := load()
	if err != nil {
		return err
	}
	var repos []string
	for i, t := range targets {
		if strings.Contains(t, "trendshift.io/repositories/") {
			repo, err := trendshiftRepo(t)
			if err != nil {
				return err
			}
			targets[i] = repo
		}
		if r, ok := parseRepo(targets[i]); ok {
			repos = append(repos, r)
		}
	}
	facts, missing, err := map[string]Facts{}, []string(nil), nil
	if len(repos) > 0 {
		if facts, missing, err = fetchFacts(repos); err != nil {
			return err
		}
	}
	for _, m := range missing {
		fmt.Fprintf(os.Stderr, "skipped %s: GitHub cannot find it\n", m)
	}
	added := 0
	for _, target := range targets {
		t, err := inv.newTool(target, facts, a, purpose)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		if t == nil {
			continue
		}
		if errs := inv.validate(t); len(errs) > 0 {
			return errors.New(strings.Join(errs, "\n"))
		}
		if err := inv.save(t); err != nil {
			return err
		}
		inv.Tools = append(inv.Tools, t)
		added++
		fmt.Printf("added tools/%s.toml  %s, %s: %s\n", t.Slug, t.Category, t.Status, t.Purpose)
	}
	if added == 0 {
		return nil
	}
	return inv.writeAll()
}

func looksLikeTarget(w string) bool {
	if _, ok := parseRepo(w); ok {
		return true
	}
	return strings.HasPrefix(w, "https://") || strings.HasPrefix(w, "http://")
}

// newTool builds an entry for one target, or returns nil when it is already in.
func (inv *Inventory) newTool(target string, facts map[string]Facts, a args, purpose string) (*Tool, error) {
	source := a.first("source")
	if source == "" {
		source = "manual"
	}
	t := &Tool{
		Category: a.first("c", "category"), Status: a.first("s", "status"),
		Decision: a.first("d", "decision"), Name: a.first("n", "name"),
		Decided: a.first("decided"), Record: a.first("record"),
		Tags: splitTags(a.first("t", "tags")), Source: source, Added: today, Purpose: purpose,
	}
	var f Facts
	if repo, ok := parseRepo(target); ok {
		var found bool
		if f, found = facts[strings.ToLower(repo)]; !found {
			return nil, nil
		}
		repo = f.Repo // GitHub's spelling, after renames
		if old := inv.byRepo(repo); old != nil {
			fmt.Printf("already in: tools/%s.toml (%s): %s\n", old.Slug, old.Status, old.Purpose)
			return nil, nil
		}
		inv.Facts[strings.ToLower(repo)] = f
		t.Repo = repo
		owner, name, _ := strings.Cut(repo, "/")
		if t.Name == "" {
			t.Name = name
		}
		t.Slug = inv.newSlug(name, owner)
	} else {
		u, err := url.Parse(target)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("skipped %s: not owner/repo or a URL", target)
		}
		if old := inv.lookup(target); old != nil {
			fmt.Printf("already in: tools/%s.toml (%s): %s\n", old.Slug, old.Status, old.Purpose)
			return nil, nil
		}
		t.URL = target
		if t.Name == "" {
			t.Name = strings.Split(strings.TrimPrefix(u.Hostname(), "www."), ".")[0]
		}
		t.Slug = inv.newSlug(t.Name, "")
	}
	if t.Purpose == "" {
		t.Purpose = cleanText(f.Description)
	}
	if t.Purpose == "" {
		return nil, fmt.Errorf("skipped %s: no description to use; give the purpose after the target", target)
	}
	if t.Category == "" {
		t.Category = inv.inferCategory(t.Name, t.Purpose+" "+f.Description, f.Topics)
	}
	if t.Status == "" {
		t.Status = "spotted"
	}
	if t.Decision == "" {
		t.Decision = fmt.Sprintf("Captured %s (%s); not evaluated yet.", today, source)
	}
	if t.Decided == "" && decidedStatuses[t.Status] {
		t.Decided = today
	}
	return t, nil
}

func splitTags(s string) []string {
	var tags []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

// writeAll saves the facts and re-renders the README after any change.
func (inv *Inventory) writeAll() error {
	if err := inv.saveFacts(); err != nil {
		return err
	}
	return inv.writeReadme()
}

func cmdSet(raw []string) error {
	if len(raw) < 2 {
		return errors.New("usage: tool set <slug|owner/repo> key=value... (keys: name repo url category status purpose decision note decided record tags source added)")
	}
	inv, err := load()
	if err != nil {
		return err
	}
	t := inv.lookup(raw[0])
	if t == nil {
		return fmt.Errorf("%s is not in the inventory; `tool find` it or `tool add` it", raw[0])
	}
	statusChanged := false
	for _, kv := range raw[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return fmt.Errorf("%q is not key=value", kv)
		}
		v = strings.TrimSpace(v)
		fields := map[string]*string{
			"name": &t.Name, "repo": &t.Repo, "url": &t.URL, "category": &t.Category,
			"status": &t.Status, "purpose": &t.Purpose, "decision": &t.Decision,
			"note": &t.Note, "decided": &t.Decided, "record": &t.Record,
			"source": &t.Source, "added": &t.Added,
		}
		switch {
		case k == "tags":
			t.Tags = splitTags(v)
		case fields[k] != nil:
			if k == "status" && v != t.Status {
				statusChanged = true
			}
			*fields[k] = v
		default:
			return fmt.Errorf("unknown key %q", k)
		}
	}
	if statusChanged && decidedStatuses[t.Status] && !strings.Contains(strings.Join(raw, " "), "decided=") {
		t.Decided = today
	}
	if errs := inv.validate(t); len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	if err := inv.save(t); err != nil {
		return err
	}
	fmt.Printf("updated tools/%s.toml\n", t.Slug)
	return inv.writeReadme()
}

func cmdShow(raw []string) error {
	if len(raw) != 1 {
		return errors.New("usage: tool show <slug|owner/repo>")
	}
	inv, err := load()
	if err != nil {
		return err
	}
	t := inv.lookup(raw[0])
	if t == nil {
		return fmt.Errorf("%s is not in the inventory", raw[0])
	}
	data, err := os.ReadFile(inv.toolPath(t.Slug))
	if err != nil {
		return err
	}
	fmt.Printf("# tools/%s.toml\n%s", t.Slug, data)
	if f, ok := inv.facts(t); ok {
		fmt.Printf("\n# GitHub, %s\n%s · %d stars · %s · %s · last push %s", f.Fetched, f.Repo, f.Stars,
			orDash(f.License), orDash(f.Language), orDash(f.Pushed))
		if f.Archived {
			fmt.Print(" · ARCHIVED")
		}
		fmt.Printf("\n%s\n", f.Description)
		if len(f.Topics) > 0 {
			fmt.Printf("topics: %s\n", strings.Join(f.Topics, ", "))
		}
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func cmdFind(raw []string) error {
	a, err := parseArgs(raw, []string{"s", "status", "c", "category"}, nil)
	if err != nil {
		return err
	}
	status, category := a.first("s", "status"), a.first("c", "category")
	if len(a.pos) == 0 && status == "" && category == "" {
		return errors.New("usage: tool find <words>... [-s status] [-c category]")
	}
	inv, err := load()
	if err != nil {
		return err
	}
	hits := inv.find(a.pos, status, category)
	if len(hits) == 0 {
		fmt.Println("nothing matches; for something new, ask tech-advisor or `tool scan`")
		return nil
	}
	limit := 20
	if len(a.pos) == 0 {
		limit = len(hits)
	}
	for i, h := range hits {
		if i == limit {
			fmt.Printf("… %d more; narrow the words or add -s/-c\n", len(hits)-limit)
			break
		}
		t := h.tool
		stars := ""
		if f, ok := inv.facts(t); ok {
			stars = "★" + shortCount(f.Stars)
		}
		fmt.Printf("%-24s %-9s %-15s %6s  %s\n%-24s why: %s\n", t.Slug, t.Status, t.Category, stars, t.Purpose, "", t.Decision)
		if t.Note != "" {
			fmt.Printf("%-24s note: %s\n", "", t.Note)
		}
	}
	return nil
}

type hit struct {
	tool  *Tool
	score int
}

// find ranks entries by how many of the words they contain, weighting the
// name, purpose and tags over the description, topics and decision.
func (inv *Inventory) find(words []string, status, category string) []hit {
	var terms []string
	for _, w := range words {
		w = strings.ToLower(strings.Trim(w, ",.;:!?\"'"))
		if len(w) > 3 {
			w = strings.TrimSuffix(w, "s")
		}
		if w != "" && !stopWords[w] {
			terms = append(terms, w)
		}
	}
	var hits []hit
	for _, t := range inv.Tools {
		if (status != "" && t.Status != status) || (category != "" && t.Category != category) {
			continue
		}
		f, _ := inv.facts(t)
		strong := strings.ToLower(strings.Join([]string{t.Name, t.Repo, t.Slug, t.Purpose, t.Note, strings.Join(t.Tags, " ")}, " "))
		weak := strings.ToLower(strings.Join([]string{f.Description, strings.Join(f.Topics, " "), t.Decision, t.Category}, " "))
		score, matched := 0, 0
		for _, term := range terms {
			s := 0
			if strings.Contains(strong, term) {
				s += 3
			}
			if strings.Contains(weak, term) {
				s++
			}
			if s > 0 {
				matched++
			}
			score += s
		}
		if len(terms) > 0 && (matched == 0 || matched*2 < len(terms)) {
			continue
		}
		score += matched * 10 // covering more words beats repeating one
		hits = append(hits, hit{t, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return statusRank(hits[i].tool.Status) < statusRank(hits[j].tool.Status)
	})
	return hits
}

var stopWords = map[string]bool{"a": true, "an": true, "the": true, "for": true, "to": true, "of": true,
	"and": true, "or": true, "in": true, "on": true, "with": true, "my": true, "i": true, "tool": true, "app": true}

func cmdStars(raw []string) error {
	a, err := parseArgs(raw, nil, []string{"dry-run", "n"})
	if err != nil {
		return err
	}
	inv, err := load()
	if err != nil {
		return err
	}
	stars, err := fetchStars()
	if err != nil {
		return err
	}
	added := 0
	for i := len(stars) - 1; i >= 0; i-- { // oldest first, so older repos keep the short slugs
		s := stars[i]
		if inv.byRepo(s.Facts.Repo) != nil {
			continue
		}
		owner, name, _ := strings.Cut(s.Facts.Repo, "/")
		purpose := cleanText(s.Facts.Description)
		if purpose == "" {
			purpose = "No description on GitHub; read the README and say what it is for."
		}
		t := &Tool{
			Slug: inv.newSlug(name, owner), Name: name, Repo: s.Facts.Repo,
			Category: inv.inferCategory(name, s.Facts.Description, s.Facts.Topics),
			Status:   "spotted", Purpose: purpose, Source: "github-star", Added: s.Date,
			Decision: fmt.Sprintf("Starred on GitHub %s; not evaluated yet.", s.Date),
		}
		fmt.Printf("%-28s %-15s %s\n", t.Slug, t.Category, t.Purpose)
		added++
		if a.bools["dry-run"] || a.bools["n"] {
			inv.Tools = append(inv.Tools, t) // so later slugs see this one
			continue
		}
		inv.Facts[strings.ToLower(t.Repo)] = s.Facts
		if err := inv.save(t); err != nil {
			return err
		}
		inv.Tools = append(inv.Tools, t)
	}
	switch {
	case added == 0:
		fmt.Printf("all %d stars are in the inventory\n", len(stars))
		return nil
	case a.bools["dry-run"] || a.bools["n"]:
		fmt.Printf("%d of %d stars would be added (dry run)\n", added, len(stars))
		return nil
	}
	fmt.Printf("added %d of %d stars as spotted; give each a purpose and decision with `tool set`\n", added, len(stars))
	return inv.writeAll()
}

func cmdRefresh(raw []string) error {
	if len(raw) > 0 {
		return errors.New("usage: tool refresh")
	}
	inv, err := load()
	if err != nil {
		return err
	}
	var repos []string
	for _, t := range inv.Tools {
		if t.Repo != "" {
			repos = append(repos, t.Repo)
		}
	}
	facts, missing, err := fetchFacts(repos)
	if err != nil {
		return err
	}
	inv.Facts = facts
	for _, t := range inv.Tools {
		f, ok := inv.facts(t)
		switch {
		case !ok:
		case !strings.EqualFold(f.Repo, t.Repo):
			fmt.Printf("renamed: %s is now %s; run `tool set %s repo=%s`\n", t.Repo, f.Repo, t.Slug, f.Repo)
		case f.Archived && t.Status != "rejected" && t.Status != "retired":
			fmt.Printf("archived: %s (%s, %s)\n", t.Repo, t.Slug, t.Status)
		}
	}
	for _, m := range missing {
		fmt.Printf("missing on GitHub: %s\n", m)
	}
	fmt.Printf("refreshed %d of %d repos\n", len(facts), len(repos))
	return inv.writeAll()
}

func cmdRender(raw []string) error {
	inv, err := load()
	if err != nil {
		return err
	}
	return inv.writeReadme()
}

func cmdCheck(raw []string) error {
	inv, err := load()
	if err != nil {
		return err
	}
	var errs []string
	seen := map[string]string{}
	for _, t := range inv.Tools {
		errs = append(errs, inv.validate(t)...)
		if t.Repo != "" {
			key := strings.ToLower(t.Repo)
			if other, dup := seen[key]; dup {
				errs = append(errs, fmt.Sprintf("tools/%s.toml: repo %s is also in tools/%s.toml", t.Slug, t.Repo, other))
			}
			seen[key] = t.Slug
		}
	}
	readme, err := os.ReadFile(inv.readmePath())
	if err != nil {
		return err
	}
	want, err := inv.renderInto(string(readme))
	if err != nil {
		errs = append(errs, err.Error())
	} else if want != string(readme) {
		errs = append(errs, "README.md is out of date: run `tool render`")
	}
	missing := 0
	for _, t := range inv.Tools {
		if _, ok := inv.facts(t); t.Repo != "" && !ok {
			missing++
		}
	}
	if missing > 0 {
		fmt.Printf("note: %d repos have no facts yet; run `tool refresh`\n", missing)
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	fmt.Printf("ok: %d tools\n", len(inv.Tools))
	return nil
}
