package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joho/godotenv"

	"minimal_spotify/spotifyapi"
	"minimal_spotify/tui"
)

func main() {
	_ = godotenv.Load() // Ignore error if .env doesn't exist, as env vars might be set globally

	client, err := spotifyapi.InitAuth()
	if err != nil {
		fmt.Printf("Failed to initialize Spotify Auth: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(tui.NewApp(client), tea.WithAltScreen(), tea.WithMouseAllMotion())
	tui.Program = p
	if _, err := p.Run(); err != nil {
		fmt.Printf("Alas, there's been an error: %v", err)
		os.Exit(1)
	}
}
