package github

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type enumMappingGuard struct {
	typeName string
	mapped   func(value string) bool
}

var enumMappingGuards = []enumMappingGuard{
	{typeName: "PullRequestState", mapped: inTable(stateByGitHub)},
	{typeName: "MergeableState", mapped: inTable(conflictsByMergeable)},
	{typeName: "MergeStateStatus", mapped: inTable(mergeStatusByGitHub)},
	{typeName: "PullRequestReviewDecision", mapped: inTable(missingApprovalsByDecision)},
	{typeName: "StatusState", mapped: inTable(pipelineStatusByRollup)},
	{typeName: "CheckStatusState", mapped: inTable(pipelineStatusByCheckStatus)},
	{typeName: "CheckConclusionState", mapped: inTable(pipelineStatusByConclusion)},
	{typeName: "PullRequestReviewState", mapped: inTable(reviewStateByGitHub)},
}

type fieldUse struct {
	field string
	args  []string
}

var usedFields = map[string][]fieldUse{
	"Query":                       {{field: "search", args: []string{"query", "type", "first"}}, {field: "viewer"}, {field: "user", args: []string{"login"}}, {field: "repository", args: []string{"owner", "name"}}},
	"User":                        {{field: "login"}, {field: "name"}, {field: "organizations", args: []string{"first"}}, {field: "repositories", args: []string{"first", "isArchived", "affiliations", "ownerAffiliations", "orderBy"}}},
	"Organization":                {{field: "login"}},
	"Repository":                  {{field: "nameWithOwner"}, {field: "pullRequest", args: []string{"number"}}},
	"Actor":                       {{field: "login"}},
	"Bot":                         {{field: "login"}},
	"Mannequin":                   {{field: "login"}},
	"Team":                        {{field: "combinedSlug"}},
	"ReviewRequest":               {{field: "requestedReviewer"}},
	"PullRequestReview":           {{field: "state"}, {field: "author"}, {field: "url"}, {field: "body"}, {field: "submittedAt"}},
	"PullRequestReviewThread":     {{field: "isResolved"}, {field: "path"}, {field: "line"}, {field: "originalLine"}, {field: "diffSide"}, {field: "comments", args: []string{"first"}}},
	"PullRequestReviewComment":    {{field: "url"}, {field: "author"}, {field: "body"}, {field: "createdAt"}},
	"IssueComment":                {{field: "url"}, {field: "author"}, {field: "body"}, {field: "createdAt"}},
	"Label":                       {{field: "name"}},
	"StatusCheckRollup":           {{field: "state"}, {field: "contexts", args: []string{"first"}}},
	"CheckRun":                    {{field: "name"}, {field: "status"}, {field: "conclusion"}, {field: "detailsUrl"}, {field: "url"}, {field: "startedAt"}, {field: "completedAt"}, {field: "checkSuite"}},
	"StatusContext":               {{field: "context"}, {field: "state"}, {field: "targetUrl"}, {field: "createdAt"}},
	"CheckSuite":                  {{field: "app"}, {field: "workflowRun"}},
	"App":                         {{field: "name"}},
	"WorkflowRun":                 {{field: "databaseId"}, {field: "workflow"}},
	"Workflow":                    {{field: "name"}},
	"SearchResultItemConnection":  {{field: "issueCount"}, {field: "nodes"}},
	"PageInfo":                    {{field: "hasNextPage"}},
	"PullRequestCommitConnection": {{field: "totalCount"}},
	"PullRequest": {
		{field: "number"}, {field: "title"}, {field: "url"}, {field: "isDraft"}, {field: "state"}, {field: "repository"},
		{field: "author"}, {field: "reviewRequests", args: []string{"first"}}, {field: "latestReviews", args: []string{"first"}},
		{field: "headRefName"}, {field: "baseRefName"}, {field: "updatedAt"}, {field: "mergeable"}, {field: "mergeStateStatus"},
		{field: "reviewDecision"}, {field: "statusCheckRollup"}, {field: "totalCommentsCount"},
		{field: "reviewThreads", args: []string{"first"}}, {field: "additions"}, {field: "deletions"}, {field: "changedFiles"},
		{field: "createdAt"}, {field: "body"}, {field: "assignees", args: []string{"first"}}, {field: "labels", args: []string{"first"}},
		{field: "commits"}, {field: "headRefOid"}, {field: "comments", args: []string{"first"}}, {field: "reviews", args: []string{"first"}},
	},
}

type schemaDump struct {
	Kind       string        `json:"kind"`
	Fields     []schemaField `json:"fields"`
	EnumValues []schemaName  `json:"enumValues"`
}

type schemaField struct {
	Name       string       `json:"name"`
	Deprecated bool         `json:"deprecated"`
	Args       []schemaName `json:"args"`
}

type schemaName struct {
	Name string `json:"name"`
}

func named(name string) func(schemaName) bool {
	return func(candidate schemaName) bool {
		return candidate.Name == name
	}
}

func inTable[V any](table map[string]V) func(string) bool {
	return func(value string) bool {
		_, ok := table[value]

		return ok
	}
}

func loadDump(t *testing.T, typeName string) schemaDump {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", "schema", typeName+".json"))

	if err != nil {
		t.Fatalf("read %s dump: %v", typeName, err)
	}

	var dump schemaDump

	if err := json.Unmarshal(raw, &dump); err != nil {
		t.Fatalf("decode %s dump: %v", typeName, err)
	}

	return dump
}

func enumValues(t *testing.T, typeName string) []string {
	t.Helper()

	dump := loadDump(t, typeName)

	if dump.Kind != "ENUM" || len(dump.EnumValues) == 0 {
		t.Fatalf("%s dump kind = %q with %d values, want a non-empty ENUM", typeName, dump.Kind, len(dump.EnumValues))
	}

	values := make([]string, 0, len(dump.EnumValues))
	for _, value := range dump.EnumValues {
		values = append(values, value.Name)
	}

	return values
}

func TestSchemaEnumValuesHaveExplicitMapping(t *testing.T) {
	for _, guard := range enumMappingGuards {
		t.Run(guard.typeName, func(t *testing.T) {
			for _, value := range enumValues(t, guard.typeName) {
				if !guard.mapped(value) {
					t.Errorf("%s.%s has no explicit mapping", guard.typeName, value)
				}
			}
		})
	}
}

func TestSchemaSearchTypesExist(t *testing.T) {
	values := enumValues(t, "SearchType")

	for _, want := range []string{"ISSUE", "REPOSITORY", "USER"} {
		if !slices.Contains(values, want) {
			t.Errorf("SearchType has no %s", want)
		}
	}
}

func TestSchemaUsedFieldsExist(t *testing.T) {
	for typeName, uses := range usedFields {
		t.Run(typeName, func(t *testing.T) {
			dump := loadDump(t, typeName)

			for _, use := range uses {
				index := slices.IndexFunc(dump.Fields, func(field schemaField) bool {
					return field.Name == use.field
				})

				if index < 0 {
					t.Errorf("%s has no field %s", typeName, use.field)

					continue
				}

				field := dump.Fields[index]

				if field.Deprecated {
					t.Errorf("%s.%s is deprecated", typeName, use.field)
				}

				for _, arg := range use.args {
					if !slices.ContainsFunc(field.Args, named(arg)) {
						t.Errorf("%s.%s has no argument %s", typeName, use.field, arg)
					}
				}
			}
		})
	}
}
