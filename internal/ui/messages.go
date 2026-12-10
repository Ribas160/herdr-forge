package ui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const clockInterval = time.Second

type clockTickMsg struct{}

type statusMessage struct {
	text    string
	isError bool
}

func (m *Model) clockTick() tea.Cmd {
	return m.after(clockInterval, func(time.Time) tea.Msg {
		return clockTickMsg{}
	})
}

func partialText(err error) (string, error) {
	var partial forge.PartialError

	if errors.As(err, &partial) {
		return partial.Error(), nil
	}

	return "", err
}
