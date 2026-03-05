package tui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
)

type Playlist struct {
	tabType      int
	tracks       *spotify.PlaylistItemPage
	playlists    *spotify.SimplePlaylistPage
	searchTracks *spotify.FullTrackPage
	cursor       int
	focused      bool
	playlistURI  string
}

func NewPlaylist(tabType int, tracks *spotify.PlaylistItemPage, playlists *spotify.SimplePlaylistPage, searchTracks *spotify.FullTrackPage, cursor int, focused bool, playlistURI string) Playlist {
	return Playlist{tabType: tabType, tracks: tracks, playlists: playlists, searchTracks: searchTracks, cursor: cursor, focused: focused, playlistURI: playlistURI}
}

func formatDuration(ms int) string {
	d := time.Duration(ms) * time.Millisecond
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}

// renderTracksList draws horizontal row cards for search result tracks or current playlist tracks.
func (p Playlist) renderTracksList(width, height int) string {
	var itemsCount int
	if p.tabType == 2 {
		itemsCount = len(p.searchTracks.Tracks)
	} else if p.tabType == 0 {
		itemsCount = len(p.tracks.Items)
	} else if p.tabType == 1 {
		itemsCount = len(p.playlists.Playlists)
	}

	// Box sizing
	const thumbW uint = 8
	const thumbH uint = 4
	const rowHeight = 3 // vertical spacing for rows

	availableHeight := height
	playButtonStr := ""
	if p.playlistURI != "" {
		buttonStyle := lipgloss.NewStyle().
			Padding(0, 1).
			Bold(true).
			Foreground(lipgloss.Color("252")).
			Background(lipgloss.Color("236")).
			MarginBottom(1)

		if p.focused && p.cursor == -1 {
			buttonStyle = buttonStyle.Foreground(lipgloss.Color("205")).Background(lipgloss.Color("238"))
		}

		playButtonStr = buttonStyle.Render("▶ PLAY PLAYLIST")
		availableHeight -= lipgloss.Height(playButtonStr) // deduct from tracking rows space
	}

	maxRows := availableHeight / rowHeight
	if maxRows <= 0 {
		maxRows = 1
	}

	c := p.cursor
	if c < 0 {
		c = 0
	}
	startRow := c / maxRows * maxRows
	endRow := startRow + maxRows

	activeRowStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("205")). // Pink accent
		Bold(true).
		Width(width - 4).
		PaddingLeft(1).
		PaddingRight(1)

	inactiveRowStyle := lipgloss.NewStyle().
		Width(width - 4).
		PaddingLeft(1).
		PaddingRight(1)

	var rows []string
	for i := startRow; i < endRow && i < itemsCount; i++ {
		var trackName, artistName, imgURL string
		var duration int

		if p.tabType == 2 {
			track := p.searchTracks.Tracks[i]
			trackName = track.Name
			if len(track.Artists) > 0 {
				artistName = track.Artists[0].Name
			}
			if len(track.Album.Images) > 0 {
				imgURL = track.Album.Images[len(track.Album.Images)-1].URL
			}
			duration = int(track.Duration)
		} else if p.tabType == 0 {
			trackItem := p.tracks.Items[i].Track.Track
			if trackItem != nil {
				trackName = trackItem.Name
				if len(trackItem.Artists) > 0 {
					artistName = trackItem.Artists[0].Name
				}
				if len(trackItem.Album.Images) > 0 {
					imgURL = trackItem.Album.Images[len(trackItem.Album.Images)-1].URL
				}
				duration = int(trackItem.Duration)
			}
		} else if p.tabType == 1 {
			playlist := p.playlists.Playlists[i]
			trackName = playlist.Name
			artistName = "Playlist • " + playlist.Owner.DisplayName
			if len(playlist.Images) > 0 {
				imgURL = playlist.Images[len(playlist.Images)-1].URL
			}
			duration = -int(playlist.Tracks.Total) // Signal track count with negative durability
		}

		style := inactiveRowStyle
		dimColor := lipgloss.Color("240")
		titleColor := lipgloss.Color("252")
		idxText := fmt.Sprintf("%d", i+1)

		if p.focused && i == p.cursor {
			style = activeRowStyle
			dimColor = lipgloss.Color("205")
			titleColor = lipgloss.Color("205")
			idxText = "▶"
		}

		// Index Number
		idxStr := lipgloss.NewStyle().
			Width(3).
			Height(int(thumbH/2)).
			Align(lipgloss.Right, lipgloss.Center).
			Foreground(dimColor).
			MarginRight(1).
			Render(idxText)

		// Thumbnail
		imgStr := lipgloss.NewStyle().Width(int(thumbW)).Height(int(thumbH/2)).Align(lipgloss.Center, lipgloss.Center).Render("")
		if imgURL != "" {
			fetched := FetchArt(imgURL, int(thumbW), int(thumbH/2))
			if fetched != "" {
				imgStr = lipgloss.NewStyle().Width(int(thumbW)).Height(int(thumbH / 2)).Render(fetched)
			}
		}

		// Song name + artist
		songName := truncate(trackName, width/2)
		artistText := ""
		if artistName != "" {
			artistText = truncate(artistName, width/2)
		}

		textBlock := lipgloss.JoinVertical(lipgloss.Left,
			lipgloss.NewStyle().Foreground(titleColor).Render(songName),
			lipgloss.NewStyle().Foreground(dimColor).Render(artistText),
		)

		textCol := lipgloss.NewStyle().
			Width((width - 29)). // idx(3) + margin(1) + thumb(8) + space(1) + durCol(10) + padding(6)
			Height(int(thumbH / 2)).
			Render(textBlock)

		// Duration or Track Count
		var dur string
		if p.tabType == 1 {
			dur = fmt.Sprintf("%d songs", -duration)
		} else {
			dur = formatDuration(duration)
		}

		durCol := lipgloss.NewStyle().
			Width(10).
			Height(int(thumbH/2)).
			Align(lipgloss.Right, lipgloss.Center).
			Foreground(dimColor).
			Render(dur)

		rowContent := lipgloss.JoinHorizontal(lipgloss.Center, idxStr, imgStr, " ", textCol, durCol)
		rows = append(rows, style.Render(rowContent))
		rows = append(rows, "") // Add a blank line for spacing
	}

	result := lipgloss.JoinVertical(lipgloss.Left, rows...)

	// Scrollbar
	scrollbar := ""
	if itemsCount > maxRows {
		pctStart := float64(startRow) / float64(itemsCount)
		pctEnd := float64(endRow) / float64(itemsCount)
		if pctEnd > 1.0 {
			pctEnd = 1.0
		}
		scrollThumbStart := int(pctStart * float64(availableHeight))
		scrollThumbEnd := int(pctEnd * float64(availableHeight))
		if scrollThumbEnd == scrollThumbStart {
			scrollThumbEnd++
		}
		var scrollRows []string
		for i := 0; i < availableHeight; i++ {
			if i >= scrollThumbStart && i < scrollThumbEnd {
				scrollRows = append(scrollRows, lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render("█"))
			} else {
				scrollRows = append(scrollRows, lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("│"))
			}
		}
		scrollbar = lipgloss.JoinVertical(lipgloss.Left, scrollRows...)
	}

	tracksWithScroll := result
	if scrollbar != "" {
		tracksWithScroll = lipgloss.JoinHorizontal(lipgloss.Top, result, " ", scrollbar)
	}

	// Lock the track grid strictly to X=2 to ensure the scrollbar handles dynamic widths properly
	pane := lipgloss.Place(width, availableHeight, lipgloss.Left, lipgloss.Top, lipgloss.NewStyle().PaddingLeft(2).Render(tracksWithScroll))

	if playButtonStr != "" {
		// Place play button aligned to X=2, matching the tracking list exactly
		wrappedButton := lipgloss.Place(width, lipgloss.Height(playButtonStr), lipgloss.Left, lipgloss.Top, lipgloss.NewStyle().PaddingLeft(2).Render(playButtonStr))
		pane = lipgloss.JoinVertical(lipgloss.Left, wrappedButton, pane)
	}

	return lipgloss.Place(width, height, lipgloss.Left, lipgloss.Top, pane)
}

func (p Playlist) View(width, height int) string {
	if p.tabType == 0 {
		if p.tracks == nil || len(p.tracks.Items) == 0 {
			return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, "No tracks in current playlist.")
		}
		return p.renderTracksList(width, height)
	} else if p.tabType == 2 {
		if p.searchTracks == nil || len(p.searchTracks.Tracks) == 0 {
			return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, "No search results found.")
		}
		return p.renderTracksList(width, height)
	} else {
		if p.playlists == nil || len(p.playlists.Playlists) == 0 {
			return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, "No playlists found.")
		}
		return p.renderTracksList(width, height)
	}

}
