package ui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
)

var (
	tabKeys     = []string{"1", "2", "3", "4"}
	sectionKeys = tabKeys
)

type keyMap struct {
	quit      key.Binding
	forceQuit key.Binding
	refresh   key.Binding
	retry     key.Binding
	up        key.Binding
	down      key.Binding
	open      key.Binding
	tabs      key.Binding
	filters   key.Binding
	repos     key.Binding
	sort      key.Binding
	sortFlip  key.Binding
	browser   key.Binding
	copyURL   key.Binding
	help      key.Binding
	closeHelp key.Binding

	switchDriver key.Binding

	formUp     key.Binding
	formDown   key.Binding
	formLeft   key.Binding
	formSort   key.Binding
	formRight  key.Binding
	formToggle key.Binding
	formPerson key.Binding
	formApply  key.Binding
	formRepos  key.Binding
	formReset  key.Binding
	formCancel key.Binding

	search      key.Binding
	searchType  key.Binding
	searchDone  key.Binding
	searchClear key.Binding

	pickerSearch key.Binding
	pickerUp     key.Binding
	pickerDown   key.Binding
	pickerToggle key.Binding
	pickerPick   key.Binding
	pickerDone   key.Binding
	pickerCancel key.Binding

	sections   key.Binding
	scrollUp   key.Binding
	scrollDown key.Binding
	back       key.Binding

	threadUp    key.Binding
	threadDown  key.Binding
	threadOpen  key.Binding
	systemNotes key.Binding
	openImage   key.Binding

	stageLeft  key.Binding
	stageRight key.Binding
	jobUp      key.Binding
	jobDown    key.Binding
	jobOpen    key.Binding

	diffUp        key.Binding
	diffDown      key.Binding
	nextFile      key.Binding
	prevFile      key.Binding
	nextHunk      key.Binding
	prevHunk      key.Binding
	fileList      key.Binding
	showFiles     key.Binding
	splitView     key.Binding
	unifiedView   key.Binding
	diffThread    key.Binding
	loadDiff      key.Binding
	copyLine      key.Binding
	openFileImage key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		quit:      key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "close")),
		forceQuit: key.NewBinding(key.WithKeys("ctrl+c")),
		refresh:   key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		retry:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "retry")),
		up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "move")),
		down:      key.NewBinding(key.WithKeys("down", "j")),
		open:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		tabs:      key.NewBinding(key.WithKeys(tabKeys...), key.WithHelp("1-4", "list")),
		filters:   key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "filters")),
		repos:     key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "repos")),
		sort:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")),
		sortFlip:  key.NewBinding(key.WithKeys("left", "right", "h", "l"), key.WithHelp("←→", "direction")),
		browser:   key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "browser")),
		copyURL:   key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy url")),
		help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		closeHelp: key.NewBinding(key.WithKeys("?", "esc", "q"), key.WithHelp("esc", "close help")),

		switchDriver: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "switch provider")),

		formUp:     key.NewBinding(key.WithKeys("up"), key.WithHelp("↑↓", "field")),
		formDown:   key.NewBinding(key.WithKeys("down")),
		formLeft:   key.NewBinding(key.WithKeys("left"), key.WithHelp("←→", "state")),
		formSort:   key.NewBinding(key.WithKeys("left"), key.WithHelp("←→", "sort")),
		formRight:  key.NewBinding(key.WithKeys("right")),
		formToggle: key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle")),
		formPerson: key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "pick person")),
		formApply:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
		formRepos:  key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "pick repos")),
		formReset:  key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reset")),
		formCancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),

		search:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		searchType:  key.NewBinding(key.WithHelp("type", "search title and description")),
		searchDone:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "done")),
		searchClear: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear")),

		pickerSearch: key.NewBinding(key.WithHelp("type", "search")),
		pickerUp:     key.NewBinding(key.WithKeys("up"), key.WithHelp("↑↓", "move")),
		pickerDown:   key.NewBinding(key.WithKeys("down")),
		pickerToggle: key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle")),
		pickerPick:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "pick")),
		pickerDone:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "done")),
		pickerCancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),

		sections:   key.NewBinding(key.WithKeys(sectionKeys...), key.WithHelp("1-4", "section")),
		scrollUp:   key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "scroll")),
		scrollDown: key.NewBinding(key.WithKeys("down", "j")),
		back:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),

		threadUp:    key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "thread")),
		threadDown:  key.NewBinding(key.WithKeys("down", "j")),
		threadOpen:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "thread in browser")),
		systemNotes: key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "system notes")),
		openImage:   key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "image")),

		stageLeft:  key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←→", "stage")),
		stageRight: key.NewBinding(key.WithKeys("right", "l")),
		jobUp:      key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "job")),
		jobDown:    key.NewBinding(key.WithKeys("down", "j")),
		jobOpen:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "job log in browser")),

		diffUp:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "line")),
		diffDown:      key.NewBinding(key.WithKeys("down", "j")),
		nextFile:      key.NewBinding(key.WithKeys("]"), key.WithHelp("]/[", "file")),
		prevFile:      key.NewBinding(key.WithKeys("[")),
		nextHunk:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n/p", "hunk")),
		prevHunk:      key.NewBinding(key.WithKeys("p")),
		fileList:      key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "file list")),
		showFiles:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "show files")),
		splitView:     key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "split view")),
		unifiedView:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "unified view")),
		diffThread:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "thread")),
		loadDiff:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "load diff")),
		copyLine:      key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy line link")),
		openFileImage: key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "open image")),
	}
}

func (k keyMap) listHints() []key.Binding {
	return []key.Binding{k.up, k.open, k.tabs, k.filters, k.search, k.sort, k.repos, k.browser, k.copyURL, k.refresh, k.help, k.quit}
}

func (k keyMap) helpHints(scrollable bool) []key.Binding {
	if scrollable {
		return []key.Binding{k.scrollUp, k.closeHelp}
	}

	return []key.Binding{k.closeHelp}
}

func (k keyMap) formHints(row formRowKind) []key.Binding {
	if row == rowSort {
		return []key.Binding{k.formUp, k.formSort, k.formApply, k.formRepos, k.formReset, k.formCancel}
	}

	act := k.formToggle

	if row == rowPerson {
		act = k.formPerson
	}

	return []key.Binding{k.formUp, k.formLeft, act, k.formApply, k.formRepos, k.formReset, k.formCancel}
}

func (k keyMap) sortHints() []key.Binding {
	return []key.Binding{k.formUp, k.sortFlip, k.formApply, k.formCancel}
}

func (k keyMap) searchHints() []key.Binding {
	return []key.Binding{k.searchType, k.searchDone, k.searchClear}
}

func (k keyMap) pickerHints() []key.Binding {
	return []key.Binding{k.pickerSearch, k.pickerUp, k.pickerToggle, k.pickerDone, k.pickerCancel}
}

func (k keyMap) userPickerHints() []key.Binding {
	return []key.Binding{k.pickerSearch, k.pickerUp, k.pickerPick, k.pickerCancel}
}

func (k keyMap) overviewHints(withImages bool) []key.Binding {
	if withImages {
		return []key.Binding{k.sections, k.scrollUp, k.openImage, k.browser, k.copyURL, k.refresh, k.back}
	}

	return []key.Binding{k.sections, k.scrollUp, k.browser, k.copyURL, k.refresh, k.back}
}

func (k keyMap) discussionsHints(withImages bool) []key.Binding {
	if withImages {
		return []key.Binding{k.sections, k.threadUp, k.threadOpen, k.openImage, k.systemNotes, k.browser, k.back}
	}

	return []key.Binding{k.sections, k.threadUp, k.threadOpen, k.systemNotes, k.browser, k.back}
}

func (k keyMap) pipelineHints() []key.Binding {
	return []key.Binding{k.sections, k.stageLeft, k.jobUp, k.jobOpen, k.refresh, k.back}
}

func (k keyMap) binaryHints(image bool) []key.Binding {
	if image {
		return []key.Binding{k.nextFile, k.openFileImage, k.browser, k.back}
	}

	return []key.Binding{k.nextFile, k.browser, k.back}
}

func (k keyMap) largeHints(loadable bool) []key.Binding {
	if loadable {
		return []key.Binding{k.nextFile, k.loadDiff, k.browser, k.back}
	}

	return []key.Binding{k.nextFile, k.browser, k.back}
}

func (k keyMap) detailHints() []key.Binding {
	return []key.Binding{k.sections, k.browser, k.copyURL, k.refresh, k.back}
}

func (k keyMap) errorHints() []key.Binding {
	return []key.Binding{k.retry, k.quit}
}

func tabForKey(msg tea.KeyPressMsg) (filter.Tab, bool) {
	index := slices.Index(tabKeys, msg.String())

	if index < 0 {
		return "", false
	}

	return filter.AllTabs()[index], true
}

func keyText(binding key.Binding) string {
	return binding.Help().Key
}

func plainHints(bindings ...key.Binding) string {
	parts := make([]string, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()
		parts = append(parts, help.Key+" "+help.Desc)
	}

	return strings.Join(parts, " · ")
}

func renderHints(s styles, bindings []key.Binding) string {
	return strings.Join(hintParts(s, bindings), s.dim.Render(" · "))
}

func hintParts(s styles, bindings []key.Binding) []string {
	parts := make([]string, 0, len(bindings))

	for _, binding := range bindings {
		help := binding.Help()

		if help.Key == "" {
			continue
		}

		parts = append(parts, s.accent.Render(help.Key)+" "+s.dim.Render(help.Desc))
	}

	return parts
}
