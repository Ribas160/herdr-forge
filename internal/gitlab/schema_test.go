package gitlab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type enumMappingGuard struct {
	typeName string
	mapped   func(value string) bool
}

var enumMappingGuards = []enumMappingGuard{
	{typeName: "DetailedMergeStatus", mapped: inTable(mergeStatusByGitLab)},
	{typeName: "PipelineStatusEnum", mapped: inTable(pipelineStatusByGitLab)},
	{typeName: "CiJobStatus", mapped: inTable(pipelineStatusByGitLab)},
	{typeName: "MergeRequestState", mapped: inTable(stateByGitLab)},
	{typeName: "MergeRequestReviewState", mapped: inTable(reviewStateByGitLab)},
}

func inTable[V any](table map[string]V) func(string) bool {
	return func(value string) bool {
		_, ok := table[value]

		return ok
	}
}

func loadEnumValues(t *testing.T, typeName string) []string {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", "schema", typeName+".json"))

	if err != nil {
		t.Fatalf("read %s dump: %v", typeName, err)
	}

	var dump struct {
		Kind       string `json:"kind"`
		EnumValues []struct {
			Name string `json:"name"`
		} `json:"enumValues"`
	}

	if err := json.Unmarshal(raw, &dump); err != nil {
		t.Fatalf("decode %s dump: %v", typeName, err)
	}

	if dump.Kind != "ENUM" {
		t.Fatalf("%s dump kind = %q, want ENUM", typeName, dump.Kind)
	}

	values := make([]string, 0, len(dump.EnumValues))
	for _, value := range dump.EnumValues {
		values = append(values, value.Name)
	}

	return values
}

func TestSchemaEnumDumpsLoad(t *testing.T) {
	for _, guard := range enumMappingGuards {
		t.Run(guard.typeName, func(t *testing.T) {
			if values := loadEnumValues(t, guard.typeName); len(values) == 0 {
				t.Fatalf("%s dump has no enum values", guard.typeName)
			}
		})
	}
}

func TestSchemaEnumValuesHaveExplicitMapping(t *testing.T) {
	for _, guard := range enumMappingGuards {
		t.Run(guard.typeName, func(t *testing.T) {
			for _, value := range loadEnumValues(t, guard.typeName) {
				if !guard.mapped(value) {
					t.Errorf("%s.%s has no explicit mapping", guard.typeName, value)
				}
			}
		})
	}
}

func loadFieldArgs(t *testing.T, typeName, field string) []string {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", "schema", typeName+".json"))

	if err != nil {
		t.Fatalf("read %s dump: %v", typeName, err)
	}

	var dump struct {
		Fields []struct {
			Name string `json:"name"`
			Args []struct {
				Name string `json:"name"`
			} `json:"args"`
		} `json:"fields"`
	}

	if err := json.Unmarshal(raw, &dump); err != nil {
		t.Fatalf("decode %s dump: %v", typeName, err)
	}

	for _, candidate := range dump.Fields {
		if candidate.Name != field {
			continue
		}

		args := make([]string, 0, len(candidate.Args))
		for _, arg := range candidate.Args {
			args = append(args, arg.Name)
		}

		return args
	}

	t.Fatalf("%s has no field %s", typeName, field)

	return nil
}

func TestSchemaConnectionsTakeEveryFilterArgument(t *testing.T) {
	everyone := forge.Query{Assignee: "alice", Reviewer: "bob", Author: "carol", Search: "cart"}

	for role, connection := range rootConnections {
		for _, typeName := range []string{"CurrentUser", "UserCore"} {
			q := everyone
			q.Groups = []forge.StateGroup{openAny}
			q.Root = role
			src, err := newSource(q)

			if err != nil {
				t.Fatalf("newSource(%s) error = %v", role, err)
			}

			requireArgs(t, typeName, connection, src)
		}
	}

	src, err := newSource(forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{"acme/shop"}, Assignee: "alice", Reviewer: "bob", Author: "carol", Search: "cart"})

	if err != nil {
		t.Fatalf("newSource(projects) error = %v", err)
	}

	requireArgs(t, "Project", "mergeRequests", src)
}

func requireArgs(t *testing.T, typeName, field string, src source) {
	t.Helper()

	args := loadFieldArgs(t, typeName, field)
	want := []string{"state", "draft", "sort", "first", "search"}

	for _, person := range src.people {
		want = append(want, person.argument)
	}

	for _, arg := range want {
		if !slices.Contains(args, arg) {
			t.Errorf("%s.%s has no argument %s", typeName, field, arg)
		}
	}
}
