package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	fileName         = "state.json"
	stateDirEnv      = "HERDR_PLUGIN_STATE_DIR"
	appDirName       = "herdr-forge"
	workspaceDirName = "workspaces"
	maxReadableName  = 40
	fileHashBytes    = 4
)

// Version 0 states come from releases where a preset tab's own person was locked to the current user.
const currentVersion = 1

// Files before version 2 held one GitLab state at the top level; version 2 keeps one state per driver.
const (
	fileVersion  = 2
	LegacyDriver = "gitlab"
)

type State struct {
	Version   int             `json:"version"`
	ActiveTab filter.Tab      `json:"active_tab"`
	Filters   []filter.Filter `json:"filters"`
}

// Saved is one workspace's file: the driver last switched to ("" when never) and each driver's own state.
type Saved struct {
	Driver  string
	Drivers map[string]State
}

type fileFormat struct {
	Version   int              `json:"version"`
	Driver    string           `json:"driver,omitempty"`
	Drivers   map[string]State `json:"drivers,omitempty"`
	ActiveTab filter.Tab       `json:"active_tab,omitempty"`
	Filters   []filter.Filter  `json:"filters,omitempty"`
}

type Store struct {
	path     string
	fallback string

	mu     sync.Mutex
	saved  Saved
	loaded bool
}

type DriverStore struct {
	store  *Store
	driver string
}

func Dir() (string, error) {
	if dir := os.Getenv(stateDirEnv); dir != "" {
		return dir, nil
	}

	home, err := os.UserHomeDir()

	if err != nil {
		return "", fmt.Errorf("resolve state dir: %w", err)
	}

	return filepath.Join(home, ".config", appDirName), nil
}

// OpenWorkspace keeps one state per herdr workspace key; "" is the single legacy state.json.
func OpenWorkspace(key string) (*Store, error) {
	dir, err := Dir()

	if err != nil {
		return nil, err
	}

	if key == "" {
		return newStore(dir), nil
	}

	return newWorkspaceStore(dir, key), nil
}

func newStore(dir string) *Store {
	return &Store{path: filepath.Join(dir, fileName)}
}

// A workspace without its own file starts from the legacy state.json, so filters saved
// before states were split per workspace carry over; that file is only ever read.
func newWorkspaceStore(dir, key string) *Store {
	return &Store{path: filepath.Join(dir, workspaceDirName, workspaceFileName(key)), fallback: filepath.Join(dir, fileName)}
}

func workspaceFileName(key string) string {
	sum := sha256.Sum256([]byte(key))

	return readableName(key) + "-" + hex.EncodeToString(sum[:fileHashBytes]) + ".json"
}

func readableName(key string) string {
	safe := strings.Map(safeFileRune, key)
	safe = strings.Trim(safe[:min(len(safe), maxReadableName)], "-.")

	if safe == "" {
		return "workspace"
	}

	return safe
}

func safeFileRune(r rune) rune {
	if r == '-' || r == '_' || r == '.' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' {
		return r
	}

	return '-'
}

func (s *Store) Path() string {
	return s.path
}

func Default() State {
	return State{Version: currentVersion, ActiveTab: filter.TabAssigned}
}

func (s *Store) Load() (Saved, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.load()
}

func (s *Store) load() (Saved, error) {
	path := s.path

	if _, err := os.Stat(path); s.fallback != "" && errors.Is(err, fs.ErrNotExist) {
		path = s.fallback
	}

	saved, err := loadFile(path)
	s.saved, s.loaded = saved, true

	return saved.clone(), err
}

func loadFile(path string) (Saved, error) {
	data, err := os.ReadFile(path)

	if errors.Is(err, fs.ErrNotExist) {
		return Saved{}, nil
	}

	if err != nil {
		return Saved{}, fmt.Errorf("read state: %w", err)
	}

	var format fileFormat

	if err := json.Unmarshal(data, &format); err != nil {
		return Saved{}, fmt.Errorf("parse state %s: %w", path, err)
	}

	return format.saved(), nil
}

func (f fileFormat) saved() Saved {
	if f.Version < fileVersion {
		legacy := State{Version: f.Version, ActiveTab: f.ActiveTab, Filters: f.Filters}

		return Saved{Drivers: map[string]State{LegacyDriver: legacy.sanitized()}}
	}

	saved := Saved{Driver: f.Driver, Drivers: map[string]State{}}

	for driver, state := range f.Drivers {
		saved.Drivers[driver] = state.sanitized()
	}

	return saved
}

func (sv Saved) State(driver string) State {
	state, ok := sv.Drivers[driver]

	if !ok {
		return Default()
	}

	return state
}

func (sv Saved) clone() Saved {
	sv.Drivers = maps.Clone(sv.Drivers)

	return sv
}

func (s *Store) Driver(driver string) *DriverStore {
	return &DriverStore{store: s, driver: driver}
}

func (d *DriverStore) Save(state State) error {
	return d.store.update(func(saved *Saved) {
		saved.Drivers[d.driver] = state
	})
}

// Remember records the driver the user switched to, so the next run in this workspace starts with it.
func (s *Store) Remember(driver string) error {
	return s.update(func(saved *Saved) {
		saved.Driver = driver
	})
}

// A store saved before it was loaded starts from the file, so one driver's save never drops another's state.
func (s *Store) update(change func(*Saved)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.loaded {
		s.load()
	}

	saved := s.saved.clone()

	if saved.Drivers == nil {
		saved.Drivers = map[string]State{}
	}

	change(&saved)

	if err := s.write(saved); err != nil {
		return err
	}

	s.saved = saved

	return nil
}

func (s *Store) write(saved Saved) error {
	format := fileFormat{Version: fileVersion, Driver: saved.Driver, Drivers: saved.Drivers}
	data, err := json.MarshalIndent(format, "", "  ")

	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	return writeAtomic(s.path, append(data, '\n'))
}

func (st State) Filter(tab filter.Tab, me string) filter.Filter {
	index := st.filterIndex(tab)

	if index < 0 {
		return filter.Default(tab, me)
	}

	saved := st.Filters[index]
	saved.States = slices.Clone(saved.States)
	saved.Repos = slices.Clone(saved.Repos)

	return saved
}

func (st *State) Upgrade(me string) {
	if st.Version >= currentVersion || me == "" {
		return
	}

	for i := range st.Filters {
		if role, ok := st.Filters[i].Tab.PresetRole(); ok {
			st.Filters[i].SetPerson(role, me)
		}
	}

	st.Version = currentVersion
}

func (st *State) SetFilter(f filter.Filter) {
	index := st.filterIndex(f.Tab)

	if index < 0 {
		st.Filters = append(st.Filters, f)

		return
	}

	st.Filters[index] = f
}

func (st State) filterIndex(tab filter.Tab) int {
	return slices.IndexFunc(st.Filters, func(f filter.Filter) bool {
		return f.Tab == tab
	})
}

func (st State) sanitized() State {
	clean := Default()
	clean.Version = st.Version

	if isKnownTab(st.ActiveTab) {
		clean.ActiveTab = st.ActiveTab
	}

	for _, saved := range st.Filters {
		saved.States = knownStatesOnly(saved.States)
		saved.Repos = saved.Repos[:min(len(saved.Repos), filter.MaxRepos)]
		saved.Search = filter.NormalizeSearch(saved.Search)
		saved.Sort = knownSortOnly(saved.Sort)

		if !isKnownTab(saved.Tab) || len(saved.States) == 0 || clean.filterIndex(saved.Tab) >= 0 {
			continue
		}

		clean.Filters = append(clean.Filters, saved)
	}

	return clean
}

func isKnownTab(tab filter.Tab) bool {
	return slices.Contains(filter.AllTabs(), tab)
}

func knownSortOnly(sort filter.Sort) filter.Sort {
	if sort.Normalized() == sort {
		return sort
	}

	return ""
}

func knownStatesOnly(states []forge.State) []forge.State {
	var known []forge.State

	for _, state := range states {
		if slices.Contains(filter.AllStates(), state) && !slices.Contains(known, state) {
			known = append(known, state)
		}
	}

	return known
}

func writeAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+fileName+"-*")

	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}

	defer os.Remove(temp.Name())

	if err := writeAndClose(temp, data); err != nil {
		return fmt.Errorf("write temp state: %w", err)
	}

	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}

	return nil
}

func writeAndClose(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		file.Close()

		return err
	}

	if err := file.Sync(); err != nil {
		file.Close()

		return err
	}

	return file.Close()
}
