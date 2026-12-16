package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func writeState(t *testing.T, dir, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(content), 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	store := newStore(filepath.Join(t.TempDir(), "nested", "dir"))
	state := State{
		Version:   currentVersion,
		ActiveTab: filter.TabCustom,
		Filters: []filter.Filter{
			{Tab: filter.TabReview, States: []forge.State{forge.StateMerged}, Repos: []string{"acme/shop"}, Reviewer: "alice", Author: "bob", Search: "fix cart"},
			{Tab: filter.TabAssigned, States: []forge.State{forge.StateOpen}, Author: "carol"},
			{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen, forge.StateClosed}, Repos: []string{"acme/cart", "acme/docs"}, Assignee: "@carol"},
		},
	}

	if err := store.Driver(LegacyDriver).Save(state); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := loadState(store)

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !reflect.DeepEqual(loaded, state) {
		t.Errorf("Load = %+v, want %+v", loaded, state)
	}
}

func TestSaveOverwritesAndLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	store := newStore(dir)

	if err := store.Driver(LegacyDriver).Save(State{ActiveTab: filter.TabReview}); err != nil {
		t.Fatalf("first Save: %v", err)
	}

	if err := store.Driver(LegacyDriver).Save(State{ActiveTab: filter.TabAuthored}); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	loaded, err := loadState(store)

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.ActiveTab != filter.TabAuthored {
		t.Errorf("ActiveTab = %q, want %q", loaded.ActiveTab, filter.TabAuthored)
	}

	entries, err := os.ReadDir(dir)

	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	if len(entries) != 1 || entries[0].Name() != fileName {
		t.Errorf("state dir holds %v, want only %s", entries, fileName)
	}

	info, err := os.Stat(store.Path())

	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("state file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestSaveFailsWhenDirIsAFile(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")

	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	if err := newStore(blocker).Driver(LegacyDriver).Save(Default()); err == nil {
		t.Error("Save into a file path succeeded, want error")
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	loaded, err := loadState(newStore(t.TempDir()))

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !reflect.DeepEqual(loaded, Default()) {
		t.Errorf("Load = %+v, want defaults", loaded)
	}
}

func TestLoadCorruptFileReturnsDefaultsAndError(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{"active_tab": "review", "filters": [`)

	loaded, err := loadState(newStore(dir))

	if err == nil {
		t.Error("Load of corrupt JSON returned no error")
	}

	if !reflect.DeepEqual(loaded, Default()) {
		t.Errorf("Load = %+v, want defaults", loaded)
	}
}

func TestLoadUnreadableFileReturnsDefaultsAndError(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, fileName), 0o700); err != nil {
		t.Fatal(err)
	}

	loaded, err := loadState(newStore(dir))

	if err == nil || !strings.Contains(err.Error(), "read state") {
		t.Errorf("Load error = %v, want a read error", err)
	}

	if !reflect.DeepEqual(loaded, Default()) {
		t.Errorf("Load = %+v, want defaults", loaded)
	}
}

func TestLoadCapsSavedRepos(t *testing.T) {
	dir := t.TempDir()
	repos := make([]string, filter.MaxRepos+5)

	for i := range repos {
		repos[i] = fmt.Sprintf("acme/repo-%d", i)
	}

	data, err := json.Marshal(State{ActiveTab: filter.TabCustom, Filters: []filter.Filter{{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Repos: repos}}})

	if err != nil {
		t.Fatal(err)
	}

	writeState(t, dir, string(data))

	loaded, err := loadState(newStore(dir))

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	got := loaded.Filter(filter.TabCustom, "alice").Repos

	if !reflect.DeepEqual(got, repos[:filter.MaxRepos]) {
		t.Errorf("repos = %d (%v…), want the first %d", len(got), got[:1], filter.MaxRepos)
	}
}

func TestSaveRewritesCorruptFile(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, "{not json")
	store := newStore(dir)
	loaded, _ := loadState(store)
	loaded.ActiveTab = filter.TabReview

	if err := store.Driver(LegacyDriver).Save(loaded); err != nil {
		t.Fatalf("Save over corrupt file: %v", err)
	}

	reloaded, err := loadState(store)

	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}

	if reloaded.ActiveTab != filter.TabReview {
		t.Errorf("ActiveTab = %q, want %q", reloaded.ActiveTab, filter.TabReview)
	}
}

func TestLoadDropsUnknownTabsAndStates(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{
		"active_tab": "starred",
		"filters": [
			{"tab": "starred", "states": ["open"]},
			{"tab": "review", "states": ["open", "locked", "open", "merged"], "reviewer": "alice"},
			{"tab": "review", "states": ["closed"]},
			{"tab": "authored", "states": ["locked"]}
		]
	}`)

	loaded, err := loadState(newStore(dir))

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := State{
		ActiveTab: filter.TabAssigned,
		Filters: []filter.Filter{
			{Tab: filter.TabReview, States: []forge.State{forge.StateOpen, forge.StateMerged}, Reviewer: "alice"},
		},
	}

	if !reflect.DeepEqual(loaded, want) {
		t.Errorf("Load = %+v, want %+v", loaded, want)
	}
}

func TestStateFilter(t *testing.T) {
	state := State{Version: currentVersion, Filters: []filter.Filter{
		{Tab: filter.TabAssigned, States: []forge.State{forge.StateMerged}, Reviewer: "bob"},
		{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Author: "carol"},
	}}

	tests := []struct {
		name string
		tab  filter.Tab
		want filter.Filter
	}{
		{
			name: "saved preset keeps its cleared person",
			tab:  filter.TabAssigned,
			want: filter.Filter{Tab: filter.TabAssigned, States: []forge.State{forge.StateMerged}, Reviewer: "bob"},
		},
		{
			name: "saved custom filter is returned as saved",
			tab:  filter.TabCustom,
			want: filter.Filter{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Author: "carol"},
		},
		{
			name: "unsaved tab falls back to the default filter",
			tab:  filter.TabReview,
			want: filter.Default(filter.TabReview, "alice"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := state.Filter(test.tab, "alice"); !reflect.DeepEqual(got, test.want) {
				t.Errorf("Filter(%q) = %+v, want %+v", test.tab, got, test.want)
			}
		})
	}
}

func TestLoadLegacyStateFillsPresetPersonWithViewer(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{
		"active_tab": "review",
		"filters": [
			{"tab": "assigned", "states": ["open"], "assignee": "old-me", "reviewer": "bob"},
			{"tab": "review", "states": ["merged"], "repos": ["acme/shop"], "assignee": "", "reviewer": "", "author": "carol"},
			{"tab": "custom", "states": ["open"], "assignee": "carol", "reviewer": "", "author": ""}
		]
	}`)

	loaded, err := loadState(newStore(dir))

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.Version != 0 {
		t.Fatalf("Version = %d, want 0 for a file without one", loaded.Version)
	}

	loaded.Upgrade("alice")

	want := State{
		Version:   currentVersion,
		ActiveTab: filter.TabReview,
		Filters: []filter.Filter{
			{Tab: filter.TabAssigned, States: []forge.State{forge.StateOpen}, Assignee: "alice", Reviewer: "bob"},
			{Tab: filter.TabReview, States: []forge.State{forge.StateMerged}, Repos: []string{"acme/shop"}, Reviewer: "alice", Author: "carol"},
			{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Assignee: "carol"},
		},
	}

	if !reflect.DeepEqual(loaded, want) {
		t.Errorf("upgraded = %+v, want %+v", loaded, want)
	}
}

func TestUpgradeLeavesCurrentStateAlone(t *testing.T) {
	state := State{Version: currentVersion, Filters: []filter.Filter{{Tab: filter.TabAssigned, States: []forge.State{forge.StateOpen}, Author: "bob"}}}

	state.Upgrade("alice")

	if state.Filters[0].Assignee != "" {
		t.Errorf("Upgrade refilled a cleared person in a current state: %+v", state.Filters[0])
	}
}

func TestUpgradeWaitsForViewer(t *testing.T) {
	state := State{Filters: []filter.Filter{{Tab: filter.TabAssigned, States: []forge.State{forge.StateOpen}, Assignee: "old-me"}}}

	state.Upgrade("")

	if state.Version != 0 || state.Filters[0].Assignee != "old-me" {
		t.Errorf("Upgrade without a viewer changed the state: %+v", state)
	}
}

func TestDefaultStateIsCurrent(t *testing.T) {
	if Default().Version != currentVersion {
		t.Errorf("Default().Version = %d, want %d", Default().Version, currentVersion)
	}
}

func TestLoadNormalizesSearch(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", filter.MaxSearchRunes+20)
	writeState(t, dir, `{"version": 1, "active_tab": "custom", "filters": [
		{"tab": "custom", "states": ["open"], "author": "bob", "search": "  fix cart  "},
		{"tab": "review", "states": ["open"], "reviewer": "alice", "search": "`+long+`"}
	]}`)

	loaded, err := loadState(newStore(dir))

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := loaded.Filter(filter.TabCustom, "alice").Search; got != "fix cart" {
		t.Errorf("custom search = %q, want trimmed", got)
	}

	if got := loaded.Filter(filter.TabReview, "alice").Search; got != long[:filter.MaxSearchRunes] {
		t.Errorf("review search has %d runes, want %d", len(got), filter.MaxSearchRunes)
	}
}

func TestStateFilterReturnsACopy(t *testing.T) {
	state := State{Filters: []filter.Filter{
		{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Repos: []string{"acme/shop"}},
	}}

	got := state.Filter(filter.TabCustom, "alice")
	got.States[0] = forge.StateClosed
	got.Repos[0] = "acme/cart"

	saved := state.Filters[0]

	if saved.States[0] != forge.StateOpen || saved.Repos[0] != "acme/shop" {
		t.Errorf("editing the returned filter changed the state: %+v", saved)
	}
}

func TestStateSetFilter(t *testing.T) {
	var state State
	review := filter.Filter{Tab: filter.TabReview, States: []forge.State{forge.StateOpen}}
	custom := filter.Filter{Tab: filter.TabCustom, States: []forge.State{forge.StateDraft}, Repos: []string{"acme/shop"}}
	updatedReview := filter.Filter{Tab: filter.TabReview, States: []forge.State{forge.StateClosed}}

	state.SetFilter(review)
	state.SetFilter(custom)
	state.SetFilter(updatedReview)

	want := []filter.Filter{updatedReview, custom}

	if !reflect.DeepEqual(state.Filters, want) {
		t.Errorf("Filters = %+v, want %+v", state.Filters, want)
	}
}

func TestDirFromEnv(t *testing.T) {
	t.Setenv("HERDR_PLUGIN_STATE_DIR", "/tmp/herdr/plugins/herdr-forge")

	dir, err := Dir()

	if err != nil {
		t.Fatalf("Dir: %v", err)
	}

	if dir != "/tmp/herdr/plugins/herdr-forge" {
		t.Errorf("Dir = %q, want the env value", dir)
	}
}

func TestDirFallsBackToConfigHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_PLUGIN_STATE_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	dir, err := Dir()

	if err != nil {
		t.Fatalf("Dir: %v", err)
	}

	if want := filepath.Join(home, ".config", "herdr-forge"); dir != want {
		t.Errorf("Dir = %q, want %q", dir, want)
	}
}

func TestWorkspaceStoreStartsFromLegacyState(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{"version": 1, "active_tab": "review"}`)
	shop := newWorkspaceStore(dir, "shop")

	loaded, err := loadState(shop)

	if err != nil || loaded.ActiveTab != filter.TabReview {
		t.Fatalf("Load = %+v, %v; want the legacy state", loaded, err)
	}

	if err := shop.Driver(LegacyDriver).Save(State{Version: currentVersion, ActiveTab: filter.TabCustom}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if loaded, err := loadState(shop); err != nil || loaded.ActiveTab != filter.TabCustom {
		t.Fatalf("Load after Save = %+v, %v; want its own file", loaded, err)
	}

	if legacy, err := loadState(newStore(dir)); err != nil || legacy.ActiveTab != filter.TabReview {
		t.Fatalf("legacy state = %+v, %v; want it untouched", legacy, err)
	}
}

func TestWorkspaceStoresAreIsolated(t *testing.T) {
	dir := t.TempDir()
	shop, billing := newWorkspaceStore(dir, "shop"), newWorkspaceStore(dir, "billing")

	if err := shop.Driver(LegacyDriver).Save(State{Version: currentVersion, ActiveTab: filter.TabAuthored}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if loaded, err := loadState(billing); err != nil || !reflect.DeepEqual(loaded, Default()) {
		t.Fatalf("billing Load = %+v, %v; want defaults", loaded, err)
	}

	if shop.Path() == billing.Path() || filepath.Dir(shop.Path()) != filepath.Join(dir, workspaceDirName) {
		t.Fatalf("paths %q and %q", shop.Path(), billing.Path())
	}
}

func TestCorruptWorkspaceStateDoesNotFallBack(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{"version": 1, "active_tab": "review"}`)
	shop := newWorkspaceStore(dir, "shop")

	if err := os.MkdirAll(filepath.Dir(shop.Path()), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(shop.Path(), []byte(`{"active_tab": `), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, err := loadState(shop)

	if err == nil || !reflect.DeepEqual(loaded, Default()) {
		t.Fatalf("Load = %+v, %v; want defaults and an error", loaded, err)
	}
}

func TestLegacyStateMigratesToGitLabDriver(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{"active_tab": "review", "filters": [{"tab": "review", "states": ["open"], "reviewer": "bob"}]}`)
	shop := newWorkspaceStore(dir, "shop")

	saved, err := shop.Load()

	if err != nil || saved.Driver != "" || len(saved.Drivers) != 1 {
		t.Fatalf("Load = %+v, %v; want only the GitLab state and no remembered driver", saved, err)
	}

	gitlab := saved.State(LegacyDriver)

	if gitlab.Version != 0 || gitlab.ActiveTab != filter.TabReview || gitlab.Filter(filter.TabReview, "alice").Reviewer != "bob" {
		t.Fatalf("GitLab state %+v, want the legacy filters with version 0 kept for Upgrade", gitlab)
	}

	if github := saved.State("github"); !reflect.DeepEqual(github, Default()) {
		t.Fatalf("GitHub state %+v, want defaults", github)
	}

	if err := shop.Driver("github").Save(State{Version: currentVersion, ActiveTab: filter.TabCustom}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(shop.Path())

	if err != nil {
		t.Fatal(err)
	}

	var file map[string]json.RawMessage

	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}

	if string(file["version"]) != "2" || file["active_tab"] != nil || file["filters"] != nil {
		t.Fatalf("saved file is not version 2 without top-level state:\n%s", data)
	}

	reloaded, err := shop.Load()

	if err != nil || reloaded.State(LegacyDriver).Filter(filter.TabReview, "alice").Reviewer != "bob" || reloaded.State("github").ActiveTab != filter.TabCustom {
		t.Fatalf("reloaded %+v, %v; want both drivers", reloaded, err)
	}
}

func TestDriverStatesAreIsolated(t *testing.T) {
	store := newStore(t.TempDir())

	if err := store.Driver("gitlab").Save(State{Version: currentVersion, ActiveTab: filter.TabReview}); err != nil {
		t.Fatal(err)
	}

	if err := store.Driver("github").Save(State{Version: currentVersion, ActiveTab: filter.TabAuthored}); err != nil {
		t.Fatal(err)
	}

	if err := store.Driver("gitlab").Save(State{Version: currentVersion, ActiveTab: filter.TabCustom}); err != nil {
		t.Fatal(err)
	}

	saved, err := newStore(filepath.Dir(store.Path())).Load()

	if err != nil || saved.State("gitlab").ActiveTab != filter.TabCustom || saved.State("github").ActiveTab != filter.TabAuthored {
		t.Fatalf("Load = %+v, %v", saved, err)
	}
}

func TestSaveBeforeLoadKeepsOtherDrivers(t *testing.T) {
	dir := t.TempDir()

	if err := newStore(dir).Driver("github").Save(State{Version: currentVersion, ActiveTab: filter.TabReview}); err != nil {
		t.Fatal(err)
	}

	if err := newStore(dir).Driver("gitlab").Save(Default()); err != nil {
		t.Fatal(err)
	}

	if saved, err := newStore(dir).Load(); err != nil || saved.State("github").ActiveTab != filter.TabReview {
		t.Fatalf("Load = %+v, %v; want the GitHub state kept", saved, err)
	}
}

func TestRememberDriver(t *testing.T) {
	dir := t.TempDir()
	store := newStore(dir)

	if err := store.Driver("gitlab").Save(State{Version: currentVersion, ActiveTab: filter.TabReview}); err != nil {
		t.Fatal(err)
	}

	if err := store.Remember("github"); err != nil {
		t.Fatal(err)
	}

	saved, err := newStore(dir).Load()

	if err != nil || saved.Driver != "github" || saved.State("gitlab").ActiveTab != filter.TabReview {
		t.Fatalf("Load = %+v, %v; want github remembered and the GitLab state kept", saved, err)
	}
}

func TestVersion2LegacyFileIsAWorkspaceFallback(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, `{"version": 2, "driver": "github", "drivers": {"github": {"version": 1, "active_tab": "authored"}, "gitea": {"version": 1, "active_tab": "nonsense"}}}`)

	saved, err := newWorkspaceStore(dir, "shop").Load()

	if err != nil || saved.Driver != "github" || saved.State("github").ActiveTab != filter.TabAuthored {
		t.Fatalf("Load = %+v, %v", saved, err)
	}

	if saved.State("gitea").ActiveTab != filter.TabAssigned {
		t.Fatalf("unknown driver state not sanitised: %+v", saved.State("gitea"))
	}
}

func TestLoadReturnsACopy(t *testing.T) {
	store := newStore(t.TempDir())

	if err := store.Driver("github").Save(State{Version: currentVersion, ActiveTab: filter.TabReview}); err != nil {
		t.Fatal(err)
	}

	saved, _ := store.Load()
	saved.Drivers["github"] = State{ActiveTab: filter.TabCustom}

	if err := store.Remember("gitlab"); err != nil {
		t.Fatal(err)
	}

	if reloaded, _ := store.Load(); reloaded.State("github").ActiveTab != filter.TabReview {
		t.Fatalf("caller's change leaked into the store: %+v", reloaded)
	}
}

func TestWorkspaceFileName(t *testing.T) {
	tests := []struct {
		key      string
		readable string
	}{
		{key: "shop", readable: "shop"},
		{key: "shop#2", readable: "shop-2"},
		{key: "id:w4", readable: "id-w4"},
		{key: "../acme/shop", readable: "acme-shop"},
		{key: "магазин", readable: "workspace"},
		{key: "...", readable: "workspace"},
		{key: strings.Repeat("a", 60), readable: strings.Repeat("a", maxReadableName)},
	}

	for _, tt := range tests {
		name := workspaceFileName(tt.key)
		hashAndExt := len("-") + 2*fileHashBytes + len(".json")

		if !strings.HasPrefix(name, tt.readable+"-") || len(name) != len(tt.readable)+hashAndExt || !strings.HasSuffix(name, ".json") {
			t.Errorf("workspaceFileName(%q) = %q, want %q plus a hash", tt.key, name, tt.readable)
		}
	}

	if workspaceFileName("shop#2") == workspaceFileName("shop-2") {
		t.Error("keys that sanitise alike must still get different files")
	}
}

func TestOpenWorkspace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERDR_PLUGIN_STATE_DIR", dir)

	legacy, err := OpenWorkspace("")

	if err != nil || legacy.Path() != filepath.Join(dir, fileName) {
		t.Fatalf("OpenWorkspace(\"\") = %v, %v; want the legacy file", legacy, err)
	}

	shop, err := OpenWorkspace("shop")

	if err != nil || shop.Path() != filepath.Join(dir, workspaceDirName, workspaceFileName("shop")) {
		t.Fatalf("OpenWorkspace(shop) = %v, %v", shop, err)
	}
}

func loadState(s *Store) (State, error) {
	saved, err := s.Load()

	return saved.State(LegacyDriver), err
}

func TestLoadSort(t *testing.T) {
	tests := []struct {
		name string
		file string
		want map[filter.Tab]filter.Sort
		kept []filter.Filter
	}{
		{
			name: "version 2 without sort",
			file: `{"version": 2, "drivers": {"gitlab": {"version": 1, "active_tab": "review", "filters": [
				{"tab": "review", "states": ["open"], "reviewer": "alice"}
			]}}}`,
			want: map[filter.Tab]filter.Sort{filter.TabReview: ""},
		},
		{
			name: "unknown and known values",
			file: `{"version": 2, "drivers": {"gitlab": {"version": 1, "active_tab": "review", "filters": [
				{"tab": "custom", "states": ["open", "merged"], "repos": ["acme/shop"], "author": "bob", "search": "promo", "sort": "stars-desc"},
				{"tab": "review", "states": ["open"], "reviewer": "alice", "sort": "status-ready"},
				{"tab": "authored", "states": ["open"], "author": "carol", "sort": "Repo-AZ"}
			]}}}`,
			want: map[filter.Tab]filter.Sort{filter.TabCustom: "", filter.TabReview: filter.SortStatusReady, filter.TabAuthored: ""},
			kept: []filter.Filter{
				{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen, forge.StateMerged}, Repos: []string{"acme/shop"}, Author: "bob", Search: "promo"},
				{Tab: filter.TabAuthored, States: []forge.State{forge.StateOpen}, Author: "carol"},
			},
		},
		{
			name: "repo and status values from before directions",
			file: `{"version": 2, "drivers": {"gitlab": {"version": 1, "active_tab": "review", "filters": [
				{"tab": "review", "states": ["open"], "reviewer": "alice", "sort": "status"},
				{"tab": "custom", "states": ["open"], "author": "bob", "sort": "repo"}
			]}}}`,
			want: map[filter.Tab]filter.Sort{filter.TabReview: "", filter.TabCustom: ""},
		},
		{
			name: "legacy single-GitLab layout",
			file: `{"active_tab": "custom", "filters": [
				{"tab": "custom", "states": ["open"], "author": "bob", "sort": "created-asc"},
				{"tab": "review", "states": ["open"], "reviewer": "alice"}
			]}`,
			want: map[filter.Tab]filter.Sort{filter.TabCustom: filter.SortCreatedAsc, filter.TabReview: ""},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeState(t, dir, test.file)

			loaded, err := loadState(newStore(dir))

			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			for tab, want := range test.want {
				if got := loaded.Filter(tab, "alice").Sort; got != want {
					t.Errorf("%s sort = %q, want %q", tab, got, want)
				}
			}

			for _, want := range test.kept {
				if got := loaded.Filter(want.Tab, "alice"); !reflect.DeepEqual(got, want) {
					t.Errorf("%s filter = %+v, want %+v", want.Tab, got, want)
				}
			}
		})
	}
}

func TestSortSurvivesSaveAndReloadPerTabAndDriver(t *testing.T) {
	dir := t.TempDir()
	store := newStore(dir)
	gitlab := State{Version: currentVersion, ActiveTab: filter.TabReview, Filters: []filter.Filter{
		{Tab: filter.TabReview, States: []forge.State{forge.StateOpen}, Reviewer: "alice", Sort: filter.SortCreatedDesc},
		{Tab: filter.TabCustom, States: []forge.State{forge.StateOpen}, Author: "bob", Sort: filter.SortRepoZA},
	}}
	github := State{Version: currentVersion, ActiveTab: filter.TabReview, Filters: []filter.Filter{
		{Tab: filter.TabReview, States: []forge.State{forge.StateOpen}, Reviewer: "alice", Sort: filter.SortStatusBlocked},
	}}

	if err := store.Driver("gitlab").Save(gitlab); err != nil {
		t.Fatal(err)
	}

	if err := store.Driver("github").Save(github); err != nil {
		t.Fatal(err)
	}

	saved, err := newStore(dir).Load()

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		driver string
		tab    filter.Tab
		want   filter.Sort
	}{
		{driver: "gitlab", tab: filter.TabReview, want: filter.SortCreatedDesc},
		{driver: "gitlab", tab: filter.TabCustom, want: filter.SortRepoZA},
		{driver: "gitlab", tab: filter.TabAssigned, want: ""},
		{driver: "github", tab: filter.TabReview, want: filter.SortStatusBlocked},
		{driver: "github", tab: filter.TabCustom, want: ""},
	}

	for _, test := range tests {
		if got := saved.State(test.driver).Filter(test.tab, "alice").Sort; got != test.want {
			t.Errorf("%s %s sort = %q, want %q", test.driver, test.tab, got, test.want)
		}
	}
}

func TestDefaultSortIsNotWritten(t *testing.T) {
	store := newStore(t.TempDir())
	state := State{Version: currentVersion, ActiveTab: filter.TabReview, Filters: []filter.Filter{
		{Tab: filter.TabReview, States: []forge.State{forge.StateOpen}, Reviewer: "alice"},
	}}

	if err := store.Driver("gitlab").Save(state); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(store.Path())

	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(data), `"sort"`) {
		t.Errorf("saved file names a sort for the default:\n%s", data)
	}
}
