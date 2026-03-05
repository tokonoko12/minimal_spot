package tui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Search struct {
	TextInput textinput.Model
}

func NewSearch() Search {
	ti := textinput.New()
	ti.Placeholder = "Search artists, songs, or podcasts..."
	ti.Focus()
	ti.CharLimit = 156
	ti.Width = 20
	return Search{
		TextInput: ti,
	}
}

func (s *Search) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	s.TextInput, cmd = s.TextInput.Update(msg)
	return cmd
}

func (s Search) View(width int) string {
	s.TextInput.Width = width - 6 // Dynamic width adjustment
	style := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		Width(width - 4).
		Align(lipgloss.Left).
		PaddingLeft(1)

	return style.Render(s.TextInput.View())
}
