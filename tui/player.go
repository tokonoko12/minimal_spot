package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
)

type Player struct {
	state   *spotify.PlayerState
	devices []spotify.PlayerDevice
}

func NewPlayer(state *spotify.PlayerState, devices []spotify.PlayerDevice) Player {
	return Player{state: state, devices: devices}
}

func (p Player) View(width int) string {
	w := width - 2
	style := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(lipgloss.Color("236")).
		Width(w)

	deviceName := "No active device"
	// Find the active device if possible
	if p.state != nil && p.state.Device.Name != "" {
		deviceName = p.state.Device.Name
	} else {
		for _, d := range p.devices {
			if d.Active {
				deviceName = d.Name
				break
			}
		}
		// If still no active device, just show the first offline one if we have any
		if deviceName == "No active device" && len(p.devices) > 0 {
			deviceName = p.devices[0].Name // Show the last known
		}
	}

	if p.state == nil || p.state.Item == nil {
		content := lipgloss.JoinHorizontal(lipgloss.Center,
			lipgloss.NewStyle().Width(w/3).Render(""),
			lipgloss.NewStyle().Width(w/3).Align(lipgloss.Center).Foreground(lipgloss.Color("240")).Render("|◁  ▶  ▷|"),
			lipgloss.NewStyle().Width(w/3).Align(lipgloss.Right).Foreground(lipgloss.Color("240")).Render("🔊 "+deviceName),
		)
		return lipgloss.PlaceHorizontal(width, lipgloss.Center, style.Render(content))
	}

	songName := p.state.Item.Name
	artistName := "Unknown Artist"
	if len(p.state.Item.Artists) > 0 {
		artistName = p.state.Item.Artists[0].Name
	}

	maxTextWidth := (w / 3) - 10
	if maxTextWidth < 10 {
		maxTextWidth = 10
	}

	if len(songName) > maxTextWidth {
		songName = songName[:maxTextWidth-3] + "..."
	}
	if len(artistName) > maxTextWidth {
		artistName = artistName[:maxTextWidth-3] + "..."
	}

	imgStr := ""
	if p.state.Item.Album.Images != nil && len(p.state.Item.Album.Images) > 0 {
		fetched := FetchArt(p.state.Item.Album.Images[len(p.state.Item.Album.Images)-1].URL, 4, 2)
		if fetched != "" {
			imgStr = lipgloss.NewStyle().Width(4).Height(2).Render(fetched)
		} else {
			imgStr = lipgloss.NewStyle().Width(4).Height(2).Render("")
		}
	} else {
		imgStr = lipgloss.NewStyle().Width(4).Height(2).Render("")
	}

	isPlaying := p.state.Playing
	playIcon := "▐▐"
	if !isPlaying {
		playIcon = "▶"
	}

	deviceName = p.state.Device.Name

	titleColor := lipgloss.Color("252")
	dimColor := lipgloss.Color("240")
	accentColor := lipgloss.Color("205")

	textContainer := lipgloss.NewStyle().MarginLeft(2).Render(fmt.Sprintf("%s\n%s",
		lipgloss.NewStyle().Foreground(titleColor).Render(songName),
		lipgloss.NewStyle().Foreground(dimColor).Render(artistName),
	))
	leftContent := lipgloss.JoinHorizontal(lipgloss.Center, imgStr, textContainer)

	left := lipgloss.NewStyle().Width(w / 3).Render(leftContent)

	progressStr := formatDuration(int(p.state.Progress))
	durationStr := formatDuration(int(p.state.Item.Duration))

	controlsBlock := lipgloss.JoinHorizontal(lipgloss.Center,
		lipgloss.NewStyle().Foreground(dimColor).Render(progressStr+"   |◁  "),
		lipgloss.NewStyle().Foreground(accentColor).Render(playIcon),
		lipgloss.NewStyle().Foreground(dimColor).Render("  ▷|   "+durationStr),
	)

	// Draw it inside a smaller, tightly aligned container centered in the screen
	center := lipgloss.NewStyle().Width(w / 3).Align(lipgloss.Center).Render(controlsBlock)
	right := lipgloss.NewStyle().Width(w / 3).Align(lipgloss.Right).Foreground(dimColor).Render("🔊 " + deviceName)

	content := lipgloss.JoinHorizontal(lipgloss.Center, left, center, right)
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, style.Render(content))
}
