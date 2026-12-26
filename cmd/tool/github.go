package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

const repoFields = `nameWithOwner description stargazerCount isArchived pushedAt homepageUrl
primaryLanguage { name } licenseInfo { spdxId } repositoryTopics(first: 10) { nodes { topic { name } } }`

type ghRepo struct {
	NameWithOwner   string
	Description     string
	StargazerCount  int
	IsArchived      bool
	PushedAt        string
	HomepageURL     string `json:"homepageUrl"`
	PrimaryLanguage *struct{ Name string }
	LicenseInfo     *struct {
		SpdxID string `json:"spdxId"`
	}
	RepositoryTopics struct {
		Nodes []struct{ Topic struct{ Name string } }
	}
}

func (r ghRepo) facts() Facts {
	f := Facts{
		Repo: r.NameWithOwner, Description: r.Description, Stars: r.StargazerCount,
		Archived: r.IsArchived, Homepage: r.HomepageURL, Fetched: today,
	}
	if len(r.PushedAt) >= 10 {
		f.Pushed = r.PushedAt[:10]
	}
	if r.PrimaryLanguage != nil {
		f.Language = r.PrimaryLanguage.Name
	}
	if r.LicenseInfo != nil {
		f.License = r.LicenseInfo.SpdxID
	}
	for _, n := range r.RepositoryTopics.Nodes {
		f.Topics = append(f.Topics, n.Topic.Name)
	}
	return f
}

// ghGraphQL runs a query through gh. gh exits 1 when some aliases are not
// found but still prints the data, so the output is decoded either way.
func ghGraphQL(query string, extra ...string) ([]byte, error) {
	cmd := exec.Command("gh", append([]string{"api", "graphql", "-f", "query=" + query}, extra...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		var ee *exec.Error
		if errors.As(err, &ee) {
			return nil, errors.New("gh is not installed; install the GitHub CLI and run `gh auth login`")
		}
		return nil, fmt.Errorf("gh api graphql: %s", strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// fetchFacts reads facts for many repos, 50 per query. Repos GitHub cannot
// resolve are returned in missing.
func fetchFacts(repos []string) (map[string]Facts, []string, error) {
	got := map[string]Facts{}
	var missing []string
	for start := 0; start < len(repos); start += 50 {
		batch := repos[start:min(start+50, len(repos))]
		var q strings.Builder
		q.WriteString("{")
		for i, r := range batch {
			owner, name, _ := strings.Cut(r, "/")
			ownerJSON, _ := json.Marshal(owner)
			nameJSON, _ := json.Marshal(name)
			fmt.Fprintf(&q, " r%d: repository(owner: %s, name: %s) { ...F }", i, ownerJSON, nameJSON)
		}
		q.WriteString(" } fragment F on Repository { " + repoFields + " }")
		out, err := ghGraphQL(q.String())
		if err != nil {
			return nil, nil, err
		}
		var resp struct {
			Data map[string]*ghRepo
		}
		if err := json.Unmarshal(out, &resp); err != nil {
			return nil, nil, fmt.Errorf("gh output: %w", err)
		}
		for i, r := range batch {
			if repo := resp.Data[fmt.Sprintf("r%d", i)]; repo != nil {
				got[strings.ToLower(r)] = repo.facts()
			} else {
				missing = append(missing, r)
			}
		}
	}
	return got, missing, nil
}

type star struct {
	Date  string
	Facts Facts
}

// fetchStars lists the signed-in user's stars, newest first.
func fetchStars() ([]star, error) {
	query := `query($endCursor: String) { viewer { starredRepositories(first: 100, after: $endCursor,
orderBy: {field: STARRED_AT, direction: DESC}) { pageInfo { hasNextPage endCursor }
edges { starredAt node { ...F } } } } } fragment F on Repository { ` + repoFields + ` }`
	out, err := ghGraphQL(query, "--paginate")
	if err != nil {
		return nil, err
	}
	var stars []star
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var page struct {
			Data struct {
				Viewer struct {
					StarredRepositories struct {
						Edges []struct {
							StarredAt string
							Node      ghRepo
						}
					}
				}
			}
		}
		if err := dec.Decode(&page); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("gh output: %w", err)
		}
		for _, e := range page.Data.Viewer.StarredRepositories.Edges {
			stars = append(stars, star{Date: e.StarredAt[:10], Facts: e.Node.facts()})
		}
	}
	return stars, nil
}
