package tui

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
)

func renderDeviceModal(devices []spotify.PlayerDevice, cursor int, width int, height int) string {
	if len(devices) == 0 {
		box := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), true).
			Padding(1, 2).
			Render("No available devices found")
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	var rows []string
	header := lipgloss.NewStyle().Bold(true).BorderBottom(true).Render(" Select Device ")
	rows = append(rows, header)

	for i, d := range devices {
		prefix := "  "
		if i == cursor {
			prefix = "> "
		}

		icon := "🖲️"
		switch d.Type {
		case "Computer":
			icon = "💻"
		case "Smartphone":
			icon = "📱"
		case "Speaker":
			icon = "🔊"
		case "TV":
			icon = "📺"
		}

		name := d.Name
		if name == "" {
			name = "Unknown Device"
		}

		rowText := fmt.Sprintf("%s%s %s", prefix, icon, name)

		style := lipgloss.NewStyle()
		if d.Active {
			style = style.Foreground(lipgloss.Color("#1db954"))
		} else {
			style = style.Foreground(lipgloss.Color("#ffffff"))
		}

		if i == cursor {
			style = style.Bold(true)
			if !d.Active {
				style = style.Foreground(lipgloss.Color("205"))
			}
		}

		rows = append(rows, style.Render(rowText))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, rows...)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder(), true).
		Padding(1, 2).
		Render(content)

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

const devicesFile = "devices.json"

func SaveDevices(devices []spotify.PlayerDevice) error {
	f, err := os.OpenFile(devicesFile, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(devices)
}

func LoadDevices() ([]spotify.PlayerDevice, error) {
	f, err := os.Open(devicesFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var devices []spotify.PlayerDevice
	err = json.NewDecoder(f).Decode(&devices)
	return devices, err
}

func MergeDevices(live []spotify.PlayerDevice, offline []spotify.PlayerDevice) []spotify.PlayerDevice {
	deviceMap := make(map[spotify.ID]spotify.PlayerDevice)

	for _, d := range offline {
		d.Active = false // Offline devices are not active by default
		deviceMap[d.ID] = d
	}

	for _, d := range live {
		deviceMap[d.ID] = d
	}

	var merged []spotify.PlayerDevice
	for _, d := range deviceMap {
		merged = append(merged, d)
	}

	return merged
}
