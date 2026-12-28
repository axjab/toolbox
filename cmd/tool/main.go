// Command tool keeps the inventory of every tool I use or may use: one TOML
// file per tool in tools/, GitHub facts in data/facts.json, and README.md
// rendered from both.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const usage = `tool: the inventory of every tool I use or may use.

  tool add <url|owner/repo|trendshift link>... [purpose words]   capture; GitHub facts are read live
        [-c category] [-s status] [-d decision] [-n name] [-t tag,tag]
        [--source where] [--decided YYYY-MM-DD] [--record file]
  tool find <words>... [-s status] [-c category]                 what do I have for X?
  tool show <slug|owner/repo>                                     one entry and its facts
  tool set <slug|owner/repo> key=value...                         change fields (tags=a,b)
  tool tui [words...] [-s status] [-c category] [--plain]         browse saved entries; plain rows when piped
  tool scan [daily|weekly|monthly|yearly|topics|<topic>] [--all]  new repos trending on trendshift.io
  tool stars [--dry-run]                                          import GitHub stars not yet captured
  tool refresh                                                    re-read GitHub facts for every repo
  tool render                                                     rewrite the README inventory
  tool check                                                      validate entries and the README

Statuses: using, planned, candidate, spotted, retired, rejected.
Categories: see categories.toml.`

var today = time.Now().Format("2006-01-02")

func main() {
	if len(os.Args) < 2 || os.Args[1] == "-h" || os.Args[1] == "--help" || os.Args[1] == "help" {
		fmt.Println(usage)
		return
	}
	commands := map[string]func([]string) error{
		"add": cmdAdd, "find": cmdFind, "show": cmdShow, "set": cmdSet,
		"scan": cmdScan, "stars": cmdStars, "refresh": cmdRefresh,
		"render": cmdRender, "check": cmdCheck, "tui": cmdTUI,
	}
	run, ok := commands[os.Args[1]]
	if !ok {
		fail(fmt.Errorf("unknown command %q; run `tool help`", os.Args[1]))
	}
	if err := run(os.Args[2:]); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "tool:", err)
	os.Exit(1)
}

// args holds parsed command-line arguments: flags may come before or after
// positional words, so `tool add x/y fast remote desktop -c remote-access` works.
type args struct {
	pos   []string
	vals  map[string]string
	bools map[string]bool
}

func parseArgs(raw []string, valueFlags, boolFlags []string) (args, error) {
	a := args{vals: map[string]string{}, bools: map[string]bool{}}
	isValue := map[string]bool{}
	for _, f := range valueFlags {
		isValue[f] = true
	}
	isBool := map[string]bool{}
	for _, f := range boolFlags {
		isBool[f] = true
	}
	for i := 0; i < len(raw); i++ {
		w := raw[i]
		if w == "--" {
			a.pos = append(a.pos, raw[i+1:]...)
			break
		}
		if !strings.HasPrefix(w, "-") || len(w) == 1 {
			a.pos = append(a.pos, w)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(w, "-"), "=")
		switch {
		case isBool[name]:
			a.bools[name] = true
		case isValue[name]:
			if !hasVal {
				if i+1 >= len(raw) {
					return a, fmt.Errorf("%s needs a value", w)
				}
				i++
				val = raw[i]
			}
			a.vals[name] = val
		default:
			return a, fmt.Errorf("unknown flag %s; run `tool help`", w)
		}
	}
	return a, nil
}

// first returns the value of the first flag name that was given.
func (a args) first(names ...string) string {
	for _, n := range names {
		if v, ok := a.vals[n]; ok {
			return v
		}
	}
	return ""
}
