package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const trendshift = "https://trendshift.io"

// trendshift.io's robots.txt disallows /api/, so the scan reads the public
// pages only: the daily, weekly, monthly and yearly pages carry a JSON-LD
// list; topic pages carry links.
var (
	ldJSONRe    = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	repoLinkRe  = regexp.MustCompile(`href="/repositories/\d+">([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	topicLinkRe = regexp.MustCompile(`href="/topics/([a-z0-9-]+)"`)
	codeRepoRe  = regexp.MustCompile(`"codeRepository":"https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)"`)
	rangePages  = map[string]string{"daily": "/", "weekly": "/weekly", "monthly": "/monthly", "yearly": "/yearly"}
	topicSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)
	httpClient  = &http.Client{Timeout: 30 * time.Second}
)

type trendItem struct {
	Repo, Description, Language, Created string
	Keywords                             []string
}

func cmdScan(raw []string) error {
	a, err := parseArgs(raw, nil, []string{"all"})
	if err != nil {
		return err
	}
	which := "daily"
	if len(a.pos) > 1 {
		return errors.New("usage: tool scan [daily|weekly|monthly|yearly|topics|<topic>] [--all]")
	} else if len(a.pos) == 1 {
		which = a.pos[0]
	}
	if which == "topics" {
		return printTopics()
	}
	page, ok := rangePages[which]
	if !ok {
		if !topicSlugRe.MatchString(which) {
			return fmt.Errorf("%q is not a range or a topic; `tool scan topics` lists topics", which)
		}
		page = "/topics/" + which
	}
	html, err := fetchPage(trendshift + page)
	if err != nil {
		return err
	}
	items := parseTrendshift(html)
	if len(items) == 0 {
		return fmt.Errorf("no repositories found on %s%s: `tool scan topics` lists the topics; if it is one, the page layout changed", trendshift, page)
	}
	inv, err := load()
	if err != nil {
		return err
	}
	return inv.reportScan(which, items, a.bools["all"])
}

func fetchPage(url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; tool-inventory-scan)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	return string(body), err
}

// parseTrendshift reads the JSON-LD item list when the page has one, and
// falls back to repository links.
func parseTrendshift(html string) []trendItem {
	var items []trendItem
	for _, m := range ldJSONRe.FindAllStringSubmatch(html, -1) {
		var list struct {
			Type     string `json:"@type"`
			Elements []struct {
				Item struct {
					Name, Description, ProgrammingLanguage, DateCreated string
					Keywords                                            []string
				}
			} `json:"itemListElement"`
		}
		if json.Unmarshal([]byte(m[1]), &list) != nil || list.Type != "ItemList" {
			continue
		}
		for _, e := range list.Elements {
			if _, ok := parseRepo(e.Item.Name); !ok {
				continue
			}
			created := e.Item.DateCreated
			if len(created) >= 10 {
				created = created[:10]
			}
			items = append(items, trendItem{Repo: e.Item.Name, Description: e.Item.Description,
				Language: e.Item.ProgrammingLanguage, Created: created, Keywords: e.Item.Keywords})
		}
	}
	if len(items) > 0 {
		return items
	}
	seen := map[string]bool{}
	for _, m := range repoLinkRe.FindAllStringSubmatch(html, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			items = append(items, trendItem{Repo: m[1]})
		}
	}
	return items
}

func (inv *Inventory) reportScan(which string, items []trendItem, all bool) error {
	seenPath := filepath.Join(inv.Root, "data", "trendshift-seen.json")
	seen := map[string]string{}
	if data, err := os.ReadFile(seenPath); err == nil {
		if err := json.Unmarshal(data, &seen); err != nil {
			return fmt.Errorf("data/trendshift-seen.json: %w", err)
		}
	}
	var repos []string
	for _, it := range items {
		repos = append(repos, it.Repo)
	}
	facts, _, err := fetchFacts(repos)
	if err != nil {
		return err
	}
	var known []string
	shown, hidden := 0, 0
	fmt.Printf("trendshift %s, %s: %d repos\n\n", which, today, len(items))
	for _, it := range items {
		key := strings.ToLower(it.Repo)
		if t := inv.byRepo(it.Repo); t != nil {
			known = append(known, fmt.Sprintf("%s (%s)", t.Slug, t.Status))
			continue
		}
		first, wasSeen := seen[key]
		if !wasSeen {
			seen[key] = today
		}
		if wasSeen && first != today && !all {
			hidden++
			continue
		}
		shown++
		f := facts[key]
		desc := it.Description
		if desc == "" {
			desc = f.Description
		}
		line := fmt.Sprintf("%2d. %s  ★%s", shown, it.Repo, shortCount(f.Stars))
		if lang := firstNonEmpty(it.Language, f.Language); lang != "" {
			line += "  " + lang
		}
		if f.License != "" {
			line += "  " + f.License
		}
		if it.Created != "" {
			line += "  created " + it.Created
		}
		if len(it.Keywords) > 0 {
			line += "  [" + strings.Join(it.Keywords, ", ") + "]"
		}
		if wasSeen && first != today {
			line += "  (seen " + first + ")"
		}
		fmt.Printf("%s\n    %s\n", line, cleanText(desc))
	}
	if shown == 0 {
		fmt.Println("nothing new since the last scan")
	}
	if len(known) > 0 {
		fmt.Printf("\nIn the inventory: %s\n", strings.Join(known, ", "))
	}
	if hidden > 0 {
		fmt.Printf("Seen in an earlier scan and not captured: %d (--all shows them)\n", hidden)
	}
	fmt.Println("\nCapture: tool add <owner/repo> [purpose words]")
	data, err := json.MarshalIndent(seen, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(seenPath, append(data, '\n'), 0o644)
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func printTopics() error {
	html, err := fetchPage(trendshift + "/topics")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var topics []string
	for _, m := range topicLinkRe.FindAllStringSubmatch(html, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			topics = append(topics, m[1])
		}
	}
	fmt.Println(strings.Join(topics, "\n"))
	return nil
}

// trendshiftRepo turns a trendshift.io/repositories/<id> link into owner/repo.
func trendshiftRepo(link string) (string, error) {
	if !strings.HasPrefix(link, "http") {
		link = "https://" + link
	}
	html, err := fetchPage(link)
	if err != nil {
		return "", err
	}
	m := codeRepoRe.FindStringSubmatch(html)
	if m == nil {
		return "", fmt.Errorf("%s: no GitHub repository on the page", link)
	}
	return m[1], nil
}
