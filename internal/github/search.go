package github

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

var (
	loginPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
	repoNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

	errInvalidLogin = errors.New("not a valid GitHub login")
	errInvalidRepo  = errors.New("not a valid GitHub repo, want owner/name")
)

type qualifier struct {
	key   string
	value string
}

type prSearch struct {
	repos  []string
	people []qualifier
	terms  []string
	order  forge.Order
}

func newPRSearch(q forge.Query) (prSearch, error) {
	for _, repo := range q.Repos {
		if err := checkRepo(repo); err != nil {
			return prSearch{}, err
		}
	}

	people, err := peopleQualifiers(q)

	if err != nil {
		return prSearch{}, err
	}

	return prSearch{repos: q.Repos, people: people, terms: searchTerms(q.Search), order: q.Order}, nil
}

func peopleQualifiers(q forge.Query) ([]qualifier, error) {
	candidates := []qualifier{
		{key: "assignee", value: q.Assignee},
		{key: "review-requested", value: q.Reviewer},
		{key: "author", value: q.Author},
	}

	var people []qualifier

	for _, person := range candidates {
		if person.value == "" {
			continue
		}

		if err := checkLogin(person.value); err != nil {
			return nil, err
		}

		people = append(people, person)
	}

	return people, nil
}

func (s prSearch) query(states []string) string {
	parts := append([]string{"is:pr", "archived:false"}, states...)

	for _, repo := range s.repos {
		parts = append(parts, "repo:"+repo)
	}

	for _, person := range s.people {
		parts = append(parts, person.key+":"+person.value)
	}

	if len(s.terms) > 0 {
		parts = append(parts, s.terms...)
		parts = append(parts, "in:title,body")
	}

	return strings.Join(append(parts, "sort:"+githubSort(s.order)), " ")
}

func stateQualifiers(group forge.StateGroup) []string {
	switch group.State {
	case forge.StateMerged:
		return []string{"is:merged"}
	case forge.StateClosed:
		return []string{"is:closed", "is:unmerged"}
	}

	switch group.Draft {
	case forge.DraftOnly:
		return []string{"is:open", "draft:true"}
	case forge.DraftExcluded:
		return []string{"is:open", "draft:false"}
	}

	return []string{"is:open"}
}

func repoExistenceQuery(repos []string) string {
	parts := make([]string, 0, len(repos)+1)
	for _, repo := range repos {
		parts = append(parts, "repo:"+repo)
	}

	return strings.Join(append(parts, "fork:true"), " ")
}

// searchTerms quotes every word so user text can never add a qualifier (is:, repo:, -x, OR); GitHub
// search has no escape inside quotes, so quotes and backslashes are dropped instead.
func searchTerms(text string) []string {
	var terms []string

	for _, word := range strings.Fields(text) {
		word = strings.NewReplacer(`"`, "", `\`, "").Replace(word)

		if word != "" {
			terms = append(terms, `"`+word+`"`)
		}
	}

	return terms
}

func checkLogin(login string) error {
	if !loginPattern.MatchString(login) {
		return fmt.Errorf("%w: %q", errInvalidLogin, login)
	}

	return nil
}

func checkRepo(path string) error {
	if _, _, ok := splitRepo(path); !ok {
		return fmt.Errorf("%w: %q", errInvalidRepo, path)
	}

	return nil
}

func splitRepo(path string) (string, string, bool) {
	owner, name, found := strings.Cut(path, "/")

	if !found || !loginPattern.MatchString(owner) || !repoNamePattern.MatchString(name) || name == "." || name == ".." {
		return "", "", false
	}

	return owner, name, true
}
