package gitlab

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestProviderSearchUsers(t *testing.T) {
	runner := newFixtureRunner(t, "users_search.json")

	got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), "  bob  ")

	if err != nil {
		t.Fatalf("SearchUsers() error = %v", err)
	}

	want := []forge.User{{Username: "bob", Name: "Bob Stone"}, {Username: "bobby"}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("SearchUsers() = %#v, want %#v", got, want)
	}

	call := runner.call(t, "SearchUsers")

	if !reflect.DeepEqual(call.vars, map[string]any{"search": "bob"}) {
		t.Errorf("vars = %#v, want search bob", call.vars)
	}

	if !strings.Contains(call.query, "users(search: $search, active: true, humans: true, first: 20)") {
		t.Errorf("query lacks search arguments:\n%s", call.query)
	}
}

func TestProviderSearchUsersBlankTextSendsNothing(t *testing.T) {
	runner := newFixtureRunner(t, "")

	got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), " \t ")

	if err != nil || got != nil {
		t.Errorf("SearchUsers() = %#v, %v, want nil, nil", got, err)
	}

	if calls := runner.operations(); len(calls) != 0 {
		t.Errorf("blank search sent %v", calls)
	}
}

func TestUserSearchDocumentGolden(t *testing.T) {
	goldenQuery(t, "users_search", userSearchDocument("bob").text)
}

func TestUserSearchKeepsTextInVariable(t *testing.T) {
	text := `") { nodes { email } } x: users(search: "`
	doc := userSearchDocument(text)

	if strings.Contains(doc.text, text) || doc.vars["search"] != text {
		t.Errorf("search text not sent as a variable:\n%s", doc.text)
	}
}

func TestProviderSearchUsersFailures(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		failure  error
		wantErr  error
		wantText string
		want     []forge.User
	}{
		{name: "null users", data: `{"users":null}`, want: []forge.User{}},
		{name: "no nodes", data: `{"users":{"nodes":[]}}`, want: []forge.User{}},
		{name: "users not an object", data: `{"users":[]}`, wantText: "decode user search"},
		{name: "runner failure", failure: forge.ErrTimeout, wantErr: forge.ErrTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fixtureRunner{
				failures:  map[string]error{},
				responses: map[string]fixtureResponse{"SearchUsers": {Data: []byte(tt.data)}},
			}

			if tt.failure != nil {
				runner.failures["SearchUsers"] = tt.failure
			}

			got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), "bob")

			if tt.wantText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantText) {
					t.Fatalf("SearchUsers() error = %v, want %q", err, tt.wantText)
				}

				return
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SearchUsers() error = %v, want %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SearchUsers() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestProviderSearchUsersPartial(t *testing.T) {
	runner := &fixtureRunner{
		failures: map[string]error{},
		responses: map[string]fixtureResponse{
			"SearchUsers": {Data: []byte(`{"users":{"nodes":[{"username":"carol","name":"Carol Diaz"}]}}`), Errors: []string{"some users hidden"}},
		},
	}

	got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), "car")

	var partial forge.PartialError

	if !errors.As(err, &partial) || !reflect.DeepEqual(got, []forge.User{{Username: "carol", Name: "Carol Diaz"}}) {
		t.Errorf("SearchUsers() = %#v, %v, want carol with PartialError", got, err)
	}
}

func TestSchemaUserSearchArguments(t *testing.T) {
	args := loadFieldArgs(t, "Query", "users")

	for _, arg := range []string{"search", "active", "humans", "first"} {
		if !slices.Contains(args, arg) {
			t.Errorf("Query.users has no argument %s", arg)
		}
	}

	loadFieldArgs(t, "UserCore", "username")
	loadFieldArgs(t, "UserCore", "name")
}
