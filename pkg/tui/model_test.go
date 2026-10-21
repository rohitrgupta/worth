package tui

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func newTestModel(t *testing.T) *Model {
	t.Helper()
	s, err := storage.Open(filepath.Join(t.TempDir(), "worth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	m := New(context.Background(), s, "test.db")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(m.Init()())
	return m
}

func press(m *Model, key string) tea.Cmd {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func complete(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected command")
	}
	m.Update(cmd())
	if m.failed {
		t.Fatal(m.status)
	}
}

func TestAccountHoldingWorkflow(t *testing.T) {
	m := newTestModel(t)
	press(m, "down")
	press(m, "n")
	if m.editor == nil || m.editor.kind != "account" {
		t.Fatal("did not open account editor")
	}
	m.editor.fields[0].input.SetValue("Broker")
	m.editor.fields[1].input.SetValue("Local broker")
	complete(t, m, press(m, "ctrl+s"))
	if len(m.snapshot.Accounts) != 1 || m.editor != nil {
		t.Fatal("account not saved")
	}
	// Navigate to stock page with the sidebar.
	press(m, "tab")
	press(m, "down")
	press(m, "down")
	press(m, "n")
	if m.editor == nil || m.editor.kind != "holding" {
		t.Fatal("did not open holding editor")
	}
	if m.editor.fields[2].input.Value() != "stock" {
		t.Fatal("category default incorrect")
	}
	m.editor.fields[0].input.SetValue("Reliance")
	m.editor.fields[3].input.SetValue("NSE:RELIANCE")
	m.editor.fields[4].input.SetValue("10")
	m.editor.fields[5].input.SetValue("1400")
	m.editor.fields[7].input.SetValue("12")
	complete(t, m, press(m, "ctrl+s"))
	if len(m.snapshot.Holdings) != 1 || m.snapshot.Holdings[0].Value() != 14000 {
		t.Fatalf("%+v", m.snapshot)
	}
	press(m, "e")
	m.editor.fields[5].input.SetValue("NaN")
	if cmd := press(m, "ctrl+s"); cmd != nil || !m.failed || m.editor == nil {
		t.Fatal("invalid input was not retained with an error")
	}
	m.editor.fields[5].input.SetValue("1500")
	complete(t, m, press(m, "ctrl+s"))
	complete(t, m, press(m, "h"))
	if m.historyID == 0 || len(m.history) != 1 {
		t.Fatal("history not displayed")
	}
	press(m, "esc")
	press(m, "d")
	if m.confirm == nil {
		t.Fatal("delete did not require confirmation")
	}
	press(m, "n")
	if m.confirm != nil {
		t.Fatal("delete cancellation failed")
	}
	press(m, "d")
	complete(t, m, press(m, "y"))
	if len(m.snapshot.Holdings) != 0 {
		t.Fatal("holding not deleted")
	}
}

func TestLayoutBounds(t *testing.T) {
	m := newTestModel(t)
	for _, size := range [][2]int{{120, 36}, {100, 24}, {86, 22}, {80, 12}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for p := range pages {
			m.page = p
			m.renderContent()
			v := m.View()
			if lipgloss.Width(v) > size[0] || lipgloss.Height(v) > size[1] {
				t.Errorf("page %d at %dx%d: got %dx%d", p, size[0], size[1], lipgloss.Width(v), lipgloss.Height(v))
			}
		}
	}
}

func TestProjectionsAndEmptyState(t *testing.T) {
	m := newTestModel(t)
	if !strings.Contains(m.View(), "Get started:") {
		t.Fatal("missing onboarding")
	}
	m.page = 8
	m.years = 50
	press(m, "+")
	if m.years != 50 {
		t.Fatal("horizon exceeded maximum")
	}
	m.years = 1
	press(m, "-")
	if m.years != 1 {
		t.Fatal("horizon below minimum")
	}
	m.snapshot.Holdings = []portfolio.Holding{{AccountID: 1, Name: "Bad", Kind: portfolio.Cash, Units: 1, Price: math.NaN(), AsOf: "2026-10-19"}}
	m.renderContent()
	if !strings.Contains(m.view.View(), "finite") {
		t.Fatal("projection failure hidden")
	}
}

func TestContentScrolling(t *testing.T) {
	m := newTestModel(t)
	m.page = 9
	m.sidebar = false
	m.Update(tea.WindowSizeMsg{Width: 86, Height: 22})
	press(m, "j")
	if m.view.YOffset == 0 {
		t.Fatal("down did not scroll content")
	}
	press(m, "k")
	if m.view.YOffset != 0 {
		t.Fatal("up did not scroll content")
	}
}

func TestNoAccountErrorAndQuit(t *testing.T) {
	m := newTestModel(t)
	m.page = 2
	press(m, "n")
	if m.editor != nil || !m.failed {
		t.Fatal("holding editor opened without an account")
	}

	cmd := press(m, "q")
	if cmd == nil {
		t.Fatal("quit command missing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("not a quit command")
	}
}
