package tui

import (
	"github.com/charmbracelet/lipgloss"
)

type Tabs struct {
	activeTab int
}

func NewTabs(activeTab int) Tabs {
	return Tabs{activeTab: activeTab}
}

func (t Tabs) View(width int) string {
	tabs := []string{"Current Playlist", "Your Saved List", "Search Results"}

	activeStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("236")).
		Foreground(lipgloss.Color("252")).
		Bold(true).
		BorderLeft(true).
		BorderForeground(lipgloss.Color("205")).
		BorderStyle(lipgloss.ThickBorder()).
		PaddingLeft(1).
		PaddingRight(2)

	inactiveStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		PaddingLeft(3).
		PaddingRight(2)

	var renderedTabs []string
	for i, tab := range tabs {
		if i == t.activeTab {
			renderedTabs = append(renderedTabs, activeStyle.Render(tab))
		} else {
			renderedTabs = append(renderedTabs, inactiveStyle.Render(tab))
		}
	}

	tabRow := lipgloss.JoinHorizontal(lipgloss.Top, renderedTabs...)
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, tabRow) + "\n"
}
