package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
)

// Queue shows the currently playing song + upcoming queue items (no tabs).
type Queue struct {
	queue   *spotify.Queue
	cursor  int
	focused bool
}

func NewQueue(queue *spotify.Queue, cursor int, focused bool) Queue {
	return Queue{queue: queue, cursor: cursor, focused: focused}
}

const cardW = 12
const cardH = 6

type queueCard struct {
	art        string
	name       string
	artist     string
	nowPlaying bool
}

func (q Queue) View(width int) string {
	// Each card = border(2) + content(12) + margin(2) = 16 cols
	numItems := width / 16
	if numItems < 1 {
		numItems = 1
	}
	if numItems > 10 {
		numItems = 10
	}

	var items []queueCard

	// First card: currently playing track from queue API (always in sync)
	if q.queue != nil && q.queue.CurrentlyPlaying.Name != "" {
		cp := q.queue.CurrentlyPlaying
		cd := queueCard{name: cp.Name, nowPlaying: true}
		if len(cp.Artists) > 0 {
			cd.artist = cp.Artists[0].Name
		}
		if len(cp.Album.Images) > 0 {
			cd.art = FetchArt(cp.Album.Images[len(cp.Album.Images)-1].URL, cardW, cardH)
		}
		items = append(items, cd)
	}

	// Queue items — deduplicate, skip if same as currently playing
	if q.queue != nil {
		seen := map[string]bool{}
		// Seed seen with currently playing so it doesn't repeat in the upcoming list
		cp := q.queue.CurrentlyPlaying
		if cp.Name != "" {
			artist := ""
			if len(cp.Artists) > 0 {
				artist = cp.Artists[0].Name
			}
			seen[cp.Name+"||"+artist] = true
		}
		for _, item := range q.queue.Items {
			if len(items) >= 6 { // max 1 now-playing + 5 upcoming
				break
			}
			artist := ""
			if len(item.Artists) > 0 {
				artist = item.Artists[0].Name
			}
			key := item.Name + "||" + artist
			if seen[key] {
				continue
			}
			seen[key] = true
			cd := queueCard{name: item.Name, artist: artist}
			if len(item.Album.Images) > 0 {
				cd.art = FetchArt(item.Album.Images[len(item.Album.Images)-1].URL, cardW, cardH)
			}
			items = append(items, cd)
		}
	}

	// Scroll window
	startIndex := 0
	if q.cursor >= numItems {
		startIndex = q.cursor - numItems + 1
	}

	// --- Render ---

	// "Nothing in queue" state
	if len(items) == 0 {
		emptyMsg := lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			Italic(true).
			Render("Nothing in queue")
		const rowFixedHeight = cardH + 4 + 1 // match normal card height + scrollbar line
		row := lipgloss.PlaceVertical(rowFixedHeight, lipgloss.Center,
			lipgloss.PlaceHorizontal(width-2, lipgloss.Center, emptyMsg))
		return row
	}

	cap := numItems
	if len(items) < cap {
		cap = len(items)
	}

	var boxes []string
	for i := 0; i < cap; i++ {
		actualIndex := startIndex + i
		isActive := q.focused && actualIndex == q.cursor && actualIndex < len(items)

		cd := items[actualIndex]

		// Art
		var artStr string
		if cd.art != "" {
			artStr = lipgloss.NewStyle().Width(cardW).Height(cardH).Render(cd.art)
		} else {
			artStr = lipgloss.NewStyle().
				Width(cardW).Height(cardH).
				Background(lipgloss.Color("234")).
				Align(lipgloss.Center, lipgloss.Center).
				Foreground(lipgloss.Color("238")).
				Render("♪")
		}

		// Truncate labels
		name := cd.name
		artist := cd.artist
		if len(name) > cardW {
			name = name[:cardW-1] + "…"
		}
		if len(artist) > cardW {
			artist = artist[:cardW-1] + "…"
		}

		nameColor := lipgloss.Color("242")
		artistColor := lipgloss.Color("238")
		borderColor := lipgloss.Color("238")

		if cd.nowPlaying {
			nameColor = lipgloss.Color("252")
			artistColor = lipgloss.Color("205")
			borderColor = lipgloss.Color("205")
		} else if isActive {
			nameColor = lipgloss.Color("252")
			artistColor = lipgloss.Color("248")
			borderColor = lipgloss.Color("244")
		}

		nameLine := lipgloss.NewStyle().Width(cardW).Foreground(nameColor).Render(name)
		artistLine := lipgloss.NewStyle().Width(cardW).Foreground(artistColor).Render(artist)

		card := lipgloss.JoinVertical(lipgloss.Left, artStr, nameLine, artistLine)

		cardStyled := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(borderColor).
			MarginRight(1).
			MarginLeft(1).
			Render(card)

		boxes = append(boxes, cardStyled)
	}

	// Fixed-height row
	const rowFixedHeight = cardH + 4
	row := lipgloss.PlaceVertical(rowFixedHeight, lipgloss.Top,
		lipgloss.JoinHorizontal(lipgloss.Top, boxes...))

	// Scrollbar — always emit one line for stable height
	scrollbarLine := ""
	const scrollbarWidth = 20
	if len(items) > numItems {
		pctStart := float64(startIndex) / float64(len(items))
		pctEnd := float64(startIndex+numItems) / float64(len(items))
		if pctEnd > 1.0 {
			pctEnd = 1.0
		}
		scrollThumbStart := int(pctStart * float64(scrollbarWidth))
		scrollThumbEnd := int(pctEnd * float64(scrollbarWidth))
		if scrollThumbEnd == scrollThumbStart {
			scrollThumbEnd++
		}
		var sb strings.Builder
		for i := 0; i < scrollbarWidth; i++ {
			if i >= scrollThumbStart && i < scrollThumbEnd {
				sb.WriteString("█")
			} else {
				sb.WriteString("─")
			}
		}
		scrollbarLine = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render(sb.String())
	}
	row = lipgloss.JoinVertical(lipgloss.Center, row, scrollbarLine)

	return lipgloss.PlaceHorizontal(width-2, lipgloss.Center, row) + "\n"
}
