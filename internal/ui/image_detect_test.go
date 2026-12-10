package ui

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/Ribas160/herdr-forge/internal/images"
)

// detectModel runs only the image check, so a real tea.Program can be fed terminal replies.
type detectModel struct {
	images imageState
	done   bool
}

func (d *detectModel) Init() tea.Cmd {
	return d.images.requestSupport()
}

func (d *detectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		d.images.handleKittyReply(msg)
	case tea.ImageSupportMsg:
		d.images.handleSupport(msg)
		d.done = true

		return d, tea.Quit
	}

	return d, nil
}

func (d *detectModel) View() tea.View {
	return tea.NewView("")
}

func runDetection(t *testing.T, input io.Reader, herdr bool) (*detectModel, string, time.Duration) {
	t.Helper()
	model := &detectModel{images: newImageState(ImageConfig{Herdr: herdr})}
	var output bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	program := tea.NewProgram(model, tea.WithInput(input), tea.WithOutput(&output), tea.WithContext(ctx),
		tea.WithEnvironment([]string{"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=herdr"}))

	if _, err := program.Run(); err != nil {
		t.Fatalf("program: %v", err)
	}

	if !model.done {
		t.Fatal("the image check never finished")
	}

	return model, output.String(), time.Since(start)
}

func TestDetectionWithARealProgram(t *testing.T) {
	replies := "\x1b_Gi=7577;OK\x1b\\\x1b[6;16;8t\x1b[?62;22c"
	model, output, _ := runDetection(t, strings.NewReader(replies), true)

	if !strings.Contains(output, "\x1b_G") || !strings.Contains(output, "a=q") {
		t.Errorf("the Kitty query was not sent: %q", output)
	}

	if model.images.protocol != protocolKitty || model.images.cellW != 8 || model.images.cellH != 16 {
		t.Errorf("protocol %v, cell %d×%d; want Kitty with 8×16 cells", model.images.protocol, model.images.cellW, model.images.cellH)
	}
}

func TestDetectionTimesOutToHalfBlocks(t *testing.T) {
	silent, writer := io.Pipe()
	defer writer.Close()

	model, _, elapsed := runDetection(t, silent, true)

	if model.images.protocol != protocolHalfBlocks || model.images.cellW != 10 {
		t.Errorf("silent terminal: protocol %v, cell width %d; want half blocks with the default cell", model.images.protocol, model.images.cellW)
	}

	if elapsed > 3*time.Second {
		t.Errorf("the check waited %s", elapsed)
	}
}

// placeholderModel shows one Kitty placeholder line and quits after the first frame.
type placeholderModel struct {
	frames int
}

func (p *placeholderModel) Init() tea.Cmd {
	return nil
}

func (p *placeholderModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		p.frames++
	}

	if p.frames > 0 {
		return p, tea.Quit
	}

	return p, nil
}

func (p *placeholderModel) View() tea.View {
	return tea.NewView("x " + strings.Join(images.KittyPlaceholders(16, 3, 1, nil), ""))
}

func TestRendererKeepsPlaceholderCells(t *testing.T) {
	var output bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	program := tea.NewProgram(&placeholderModel{}, tea.WithInput(strings.NewReader("")), tea.WithOutput(&output), tea.WithContext(ctx),
		tea.WithWindowSize(20, 3), tea.WithEnvironment([]string{"TERM=xterm-256color", "COLORTERM=truecolor", "CLICOLOR_FORCE=1"}))

	if _, err := program.Run(); err != nil {
		t.Fatalf("program: %v", err)
	}

	for col := range 3 {
		cell := string([]rune{kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(col)})

		if !strings.Contains(output.String(), cell) {
			t.Fatalf("cell %d lost its diacritics in the rendered output %q", col, output.String())
		}
	}

	if !strings.Contains(output.String(), "38;5;16") {
		t.Errorf("image id colour lost: %q", output.String())
	}
}
