package tui

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
)

type initDataMsg struct {
	State         *spotify.PlayerState
	Recent        []spotify.RecentlyPlayedItem
	Queue         *spotify.Queue
	Playlists     *spotify.SimplePlaylistPage
	CurrentTracks *spotify.PlaylistItemPage
	URI           spotify.URI
	Devices       []spotify.PlayerDevice
	Err           error
}

type tickMsg time.Time

type pollDataMsg struct {
	State   *spotify.PlayerState
	Recent  []spotify.RecentlyPlayedItem
	Queue   *spotify.Queue
	Devices []spotify.PlayerDevice
}

type playlistFetchedMsg struct {
	URI       spotify.URI
	CurTracks *spotify.PlaylistItemPage
	Err       error
}

type playlistPlayedMsg struct {
	CurTracks *spotify.PlaylistItemPage
	Err       error
}

type searchResultMsg struct {
	Result *spotify.SearchResult
	Err    error
}

type queuedMsg struct {
	Name string
}

type clearStatusMsg struct{}

type App struct {
	width   int
	height  int
	client  *spotify.Client
	state   *spotify.PlayerState
	recent  []spotify.RecentlyPlayedItem
	queue   *spotify.Queue
	loading bool
	err     error
	search  Search

	devices      []spotify.PlayerDevice
	showDevices  bool
	deviceCursor int

	focusedPane int // 0 = default (playlist grid), 1 = top horizontal panel, 2 = search
	topTab      int // 0 = recently played, 1 = queue
	playlistTab int // 0 = Current Playlist, 1 = Your Saved, 2 = Suggested

	currentPlaylistURI spotify.URI
	currentTracks      *spotify.PlaylistItemPage
	playlists          *spotify.SimplePlaylistPage
	searchResults      *spotify.SearchResult

	cursor      int // playlist cursor
	queueCursor int // recently played or queue track cursor (horizontal)

	lastClickTime time.Time
	lastClickIdx  int
	lastClickPane int

	statusMsg string
	spinner   spinner.Model
}

func NewApp(client *spotify.Client) App {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	return App{
		client:      client,
		loading:     true,
		focusedPane: 0,
		topTab:      0,
		playlistTab: 1, // Defaulting to "Your Saved List" since it's the middle tab
		cursor:      0,
		queueCursor: 0,
		search:      NewSearch(),
		spinner:     s,
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second*3, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func pollCmd(client *spotify.Client) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		state, err := client.PlayerState(ctx)
		if err != nil {
			state = nil
		}

		recent, err := client.PlayerRecentlyPlayed(ctx)
		var recentItems []spotify.RecentlyPlayedItem
		if err == nil && len(recent) > 0 {
			recentItems = recent
		}

		queue, err := client.GetQueue(ctx)
		if err != nil {
			queue = nil
		}

		devices, err := client.PlayerDevices(ctx)
		var deviceList []spotify.PlayerDevice
		if err == nil {
			deviceList = devices
		}

		return pollDataMsg{
			State:   state,
			Recent:  recentItems,
			Queue:   queue,
			Devices: deviceList,
		}
	}
}

func loadInitialData(client *spotify.Client) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		state, err := client.PlayerState(ctx)
		if err != nil {
			// ignore error if player is just inactive
			state = nil
		}

		recent, err := client.PlayerRecentlyPlayed(ctx)
		var recentItems []spotify.RecentlyPlayedItem
		if err == nil && len(recent) > 0 {
			recentItems = recent
		}

		queue, err := client.GetQueue(ctx)
		if err != nil {
			queue = nil
		}

		playlists, err := client.CurrentUsersPlaylists(ctx)
		if err != nil {
			return initDataMsg{Err: err}
		}

		var curTracks *spotify.PlaylistItemPage
		var curURI spotify.URI
		if state != nil && string(state.PlaybackContext.Type) == "playlist" && state.PlaybackContext.URI != "" {
			parts := strings.Split(string(state.PlaybackContext.URI), ":")
			if len(parts) == 3 {
				curURI = state.PlaybackContext.URI
				curTracks, _ = client.GetPlaylistItems(ctx, spotify.ID(parts[2]))
			}
		}

		devices, err := client.PlayerDevices(ctx)
		var deviceList []spotify.PlayerDevice
		if err == nil {
			deviceList = devices
		}

		return initDataMsg{
			State:         state,
			Recent:        recentItems,
			Queue:         queue,
			Playlists:     playlists,
			CurrentTracks: curTracks,
			URI:           curURI,
			Devices:       deviceList,
		}
	}
}

func togglePlayPause(client *spotify.Client, isPlaying bool) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		var err error
		if isPlaying {
			err = client.Pause(ctx)
		} else {
			err = client.Play(ctx)
		}
		if err != nil {
			return initDataMsg{Err: err} // Just push error or reload data
		}
		return pollCmd(client)()
	}
}

func playPlaylist(client *spotify.Client, uri spotify.URI) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		opt := &spotify.PlayOptions{
			PlaybackContext: &uri,
		}
		_ = client.PlayOpt(ctx, opt)
		return pollCmd(client)()
	}
}

func fetchPlaylist(client *spotify.Client, uri spotify.URI) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		var curTracks *spotify.PlaylistItemPage
		var err error
		parts := strings.Split(string(uri), ":")
		if len(parts) == 3 {
			curTracks, err = client.GetPlaylistItems(ctx, spotify.ID(parts[2]))
		}

		return playlistFetchedMsg{
			URI:       uri,
			CurTracks: curTracks,
			Err:       err,
		}
	}
}

func playTrack(client *spotify.Client, uri spotify.URI) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		opt := &spotify.PlayOptions{
			URIs: []spotify.URI{uri},
		}
		_ = client.PlayOpt(ctx, opt)
		return pollCmd(client)()
	}
}

func nextTrack(client *spotify.Client) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		err := client.Next(ctx)
		if err != nil {
			return initDataMsg{Err: err}
		}
		return pollCmd(client)()
	}
}

func prevTrack(client *spotify.Client) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		err := client.Previous(ctx)
		if err != nil {
			return initDataMsg{Err: err}
		}
		return pollCmd(client)()
	}
}

func performSearch(client *spotify.Client, query string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		// Search for tracks, we can optionally expand to albums/artists later
		res, err := client.Search(ctx, query, spotify.SearchTypeTrack)
		return searchResultMsg{
			Result: res,
			Err:    err,
		}
	}
}

func addToQueue(client *spotify.Client, uri spotify.URI, name string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		_ = client.QueueSong(ctx, spotify.ID(strings.TrimPrefix(string(uri), "spotify:track:")))
		return queuedMsg{Name: name}
	}
}

func transferPlayback(client *spotify.Client, id spotify.ID) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		_ = client.TransferPlayback(ctx, id, true)
		return pollCmd(client)()
	}
}

func (a App) Init() tea.Cmd {
	return tea.Batch(loadInitialData(a.client), tickCmd(), textinput.Blink, a.spinner.Tick)
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tickMsg:
		cmds = append(cmds, tea.Batch(pollCmd(a.client), tickCmd()))
	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		cmds = append(cmds, cmd)
	case ImageLoadedMsg:
		// NO-OP, triggers re-render cleanly
	case pollDataMsg:
		a.state = msg.State
		if len(msg.Recent) > 0 {
			a.recent = msg.Recent
		}
		a.queue = msg.Queue
		a.devices = msg.Devices
	case initDataMsg:
		a.loading = false
		if msg.Err != nil {
			a.err = msg.Err
		} else {
			a.state = msg.State
			a.recent = msg.Recent
			a.queue = msg.Queue
			a.playlists = msg.Playlists
			a.currentTracks = msg.CurrentTracks
			a.currentPlaylistURI = msg.URI
			a.devices = msg.Devices
		}
	case playlistPlayedMsg:
		if msg.Err == nil && msg.CurTracks != nil {
			a.currentTracks = msg.CurTracks
			a.playlistTab = 0
			a.cursor = 0
		}
		cmds = append(cmds, pollCmd(a.client))
	case playlistFetchedMsg:
		if msg.Err != nil {
			a.err = msg.Err
		} else {
			a.currentPlaylistURI = msg.URI
			a.currentTracks = msg.CurTracks
			a.playlistTab = 0 // Switch to the Current Playlist tab to show tracks
			a.cursor = -1     // Focus the "Play Playlist" button
		}
	case searchResultMsg:
		if msg.Err == nil && msg.Result != nil {
			a.searchResults = msg.Result
			a.playlistTab = 2 // Switch to 'Search Results' tab
			a.cursor = 0
			a.focusedPane = 0 // Move focus to playlist grid to scroll results
		}
	case queuedMsg:
		a.statusMsg = "Added to queue: " + msg.Name
		cmds = append(cmds, pollCmd(a.client))
		cmds = append(cmds, tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
			return clearStatusMsg{}
		}))
	case clearStatusMsg:
		a.statusMsg = ""
	case tea.KeyMsg:
		// Determine focus toggling
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		if msg.String() == "esc" && a.showDevices {
			a.showDevices = false
			return a, nil
		}
		// esc on Current Playlist → jump back to Saved List
		if msg.String() == "esc" && a.focusedPane == 0 && a.playlistTab == 0 {
			a.playlistTab = 1
			a.cursor = 0
			return a, nil
		}
		if msg.String() == "tab" {
			if a.focusedPane != 2 {
				a.focusedPane = (a.focusedPane + 1) % 2
			}
			return a, nil
		}

		// Global binds
		if !a.showDevices && a.focusedPane != 2 {
			if msg.String() == "d" || msg.String() == "D" {
				a.showDevices = true
				a.deviceCursor = 0
				return a, nil
			}
			if msg.String() == "s" {
				a.focusedPane = 2
				a.search.TextInput.Focus()
				return a, nil
			}
			// b = previous tab, n = next tab
			if msg.String() == "b" {
				a.playlistTab = (a.playlistTab + 2) % 3 // wrap backwards
				a.cursor = 0
				return a, nil
			}
			if msg.String() == "n" {
				a.playlistTab = (a.playlistTab + 1) % 3 // wrap forwards
				a.cursor = 0
				return a, nil
			}
		}

		if a.showDevices {
			switch msg.String() {
			case "q", "Q":
				a.showDevices = false
			case "up", "k":
				if a.deviceCursor > 0 {
					a.deviceCursor--
				}
			case "down", "j":
				if a.deviceCursor < len(a.devices)-1 {
					a.deviceCursor++
				}
			case "enter":
				if len(a.devices) > 0 {
					cmds = append(cmds, transferPlayback(a.client, a.devices[a.deviceCursor].ID))
					a.showDevices = false
				}
			}
			return a, tea.Batch(cmds...)
		}

		// Map keys to specific panes
		if a.focusedPane == 2 {
			if msg.String() == "enter" {
				query := strings.TrimSpace(a.search.TextInput.Value())
				if query != "" {
					cmds = append(cmds, performSearch(a.client, query))
					a.focusedPane = 0
					a.search.TextInput.Blur()
				}
			} else if msg.String() == "esc" {
				a.focusedPane = 0
				a.search.TextInput.Blur()
				return a, nil
			} else {
				// Search Pane is focused, pass key events to it
				cmd := a.search.Update(msg)
				cmds = append(cmds, cmd)
			}
		} else {
			// Other panes handling standard keyboard navigation
			switch msg.String() {
			case "Q":
				return a, tea.Quit
			case "q":
				// Add focused track to queue
				if a.focusedPane == 0 {
					if a.playlistTab == 0 && a.currentTracks != nil && a.cursor < len(a.currentTracks.Items) {
						track := a.currentTracks.Items[a.cursor].Track.Track
						cmds = append(cmds, addToQueue(a.client, track.URI, track.Name))
					} else if a.playlistTab == 2 && a.searchResults != nil && a.searchResults.Tracks != nil && a.cursor < len(a.searchResults.Tracks.Tracks) {
						track := a.searchResults.Tracks.Tracks[a.cursor]
						cmds = append(cmds, addToQueue(a.client, track.URI, track.Name))
					}
				}
			case "space":
				if a.state != nil {
					cmds = append(cmds, togglePlayPause(a.client, a.state.Playing))
				}
			case "t":
				if a.focusedPane == 1 {
					a.topTab = (a.topTab + 1) % 2
					a.queueCursor = 0
				}
			case "enter":
				if a.focusedPane == 0 {
					var currentList *spotify.SimplePlaylistPage
					if a.playlistTab == 1 {
						currentList = a.playlists
					}

					if a.playlistTab == 0 {
						if a.cursor == -1 && a.currentPlaylistURI != "" {
							// "Play Playlist" button pressed
							cmds = append(cmds, playPlaylist(a.client, a.currentPlaylistURI))
						} else if a.currentTracks != nil && a.cursor >= 0 && a.cursor < len(a.currentTracks.Items) {
							trackURI := a.currentTracks.Items[a.cursor].Track.Track.URI
							cmds = append(cmds, playTrack(a.client, trackURI))
						}
					} else if a.playlistTab == 2 {
						if a.searchResults != nil && a.searchResults.Tracks != nil && a.cursor >= 0 && a.cursor < len(a.searchResults.Tracks.Tracks) {
							trackURI := a.searchResults.Tracks.Tracks[a.cursor].URI
							cmds = append(cmds, playTrack(a.client, trackURI))
						}
					} else {
						if currentList != nil && a.cursor >= 0 && a.cursor < len(currentList.Playlists) {
							cmds = append(cmds, fetchPlaylist(a.client, currentList.Playlists[a.cursor].URI))
						}
					}
				} else if a.focusedPane == 1 {
					if a.topTab == 0 {
						// Recently Played context
						if len(a.recent) > 0 && a.queueCursor < len(a.recent) {
							trackURI := a.recent[a.queueCursor].Track.URI
							cmds = append(cmds, playTrack(a.client, trackURI))
						}
					} else {
						// Queue context
						if a.queue != nil {
							// For simplicity playing specific queue items is complex via API
							// often we just want to play the current context or wait for it.
							// Currently Playing track URI:
							if a.queueCursor == 0 && a.queue.CurrentlyPlaying.URI != "" {
								cmds = append(cmds, playTrack(a.client, a.queue.CurrentlyPlaying.URI))
							} else if a.queueCursor > 0 && a.queueCursor-1 < len(a.queue.Items) {
								cmds = append(cmds, playTrack(a.client, a.queue.Items[a.queueCursor-1].URI))
							}
						}
					}
				}
			case ">":
				if a.state != nil {
					cmds = append(cmds, nextTrack(a.client))
				}
			case "<":
				if a.state != nil {
					cmds = append(cmds, prevTrack(a.client))
				}
			case "up", "k":
				if a.focusedPane == 0 {
					// Single-column list for all tabs
					if a.cursor > 0 {
						a.cursor--
					} else if a.cursor == 0 && a.playlistTab == 0 && a.currentPlaylistURI != "" {
						a.cursor = -1 // Focus play button
					} else {
						a.focusedPane = 1
					}
				}
			case "down", "j":
				if a.focusedPane == 0 {
					// Single-column list for all tabs
					maxItems := 0
					if a.playlistTab == 0 && a.currentTracks != nil {
						maxItems = len(a.currentTracks.Items)
					} else if a.playlistTab == 1 && a.playlists != nil {
						maxItems = len(a.playlists.Playlists)
					} else if a.playlistTab == 2 && a.searchResults != nil && a.searchResults.Tracks != nil {
						maxItems = len(a.searchResults.Tracks.Tracks)
					}

					if a.cursor < maxItems-1 {
						a.cursor++
					} else if a.cursor == -1 && maxItems > 0 {
						a.cursor = 0 // move down from play button to first row
					}
				} else if a.focusedPane == 1 {
					a.focusedPane = 0 // jump to playlist pane
				}
			case "left", "h":
				if a.focusedPane == 0 {
					if a.playlistTab == 0 || a.playlistTab == 2 { // Single-column list
						if a.cursor > 0 {
							a.cursor--
						} else if a.cursor == 0 && a.playlistTab == 0 && a.currentPlaylistURI != "" {
							a.cursor = -1 // Focus play button
						}
					} else { // Grid view
						if a.cursor > 0 {
							a.cursor--
						}
					}
				} else if a.focusedPane == 1 {
					if a.queueCursor > 0 {
						a.queueCursor--
					}
				}
			case "right", "l":
				if a.focusedPane == 0 {
					maxItems := 0
					if a.playlistTab == 0 && a.currentTracks != nil {
						maxItems = len(a.currentTracks.Items)
					} else if a.playlistTab == 1 && a.playlists != nil {
						maxItems = len(a.playlists.Playlists)
					} else if a.playlistTab == 2 && a.searchResults != nil && a.searchResults.Tracks != nil {
						maxItems = len(a.searchResults.Tracks.Tracks)
					}

					if a.cursor < maxItems-1 {
						a.cursor++
					} else if a.cursor == -1 && maxItems > 0 && (a.playlistTab == 0 || a.playlistTab == 2) { // Only allow moving right from play button if single column
						a.cursor = 0
					}
				} else if a.focusedPane == 1 {
					// We need to know max len based on what tab is open
					maxLen := len(a.recent)
					if a.topTab == 1 && a.queue != nil {
						maxLen = len(a.queue.Items)
						if a.queue.CurrentlyPlaying.URI != "" {
							maxLen++ // count currently playing as 0th item
						}
					}
					// Only allow scrolling right bounded by items
					// Queue will display more than 4 items (horizontal scroll later)
					if a.queueCursor < maxLen-1 {
						a.queueCursor++
					}
				}
			}
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionMotion {
			return a, nil
		}

		x, y := msg.X, msg.Y

		// Compute dynamic layout heights
		searchStr := a.search.View(a.width)
		queueStr := NewQueue(a.queue, a.queueCursor, a.focusedPane == 1).View(a.width)
		tabsStr := NewTabs(a.playlistTab).View(a.width)
		playerStr := NewPlayer(a.state, a.devices).View(a.width)

		searchHeight := lipgloss.Height(searchStr)
		queueHeight := lipgloss.Height(queueStr)
		tabsHeight := lipgloss.Height(tabsStr)

		topHeight := searchHeight + queueHeight + tabsHeight
		playerStr = NewPlayer(a.state, a.devices).View(a.width)
		playerHeight := lipgloss.Height(playerStr)

		if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
			hoveredPane := 0
			if y < searchHeight {
				hoveredPane = 2
			} else if y >= searchHeight && y < searchHeight+queueHeight {
				hoveredPane = 1
			} else if y >= topHeight && y < a.height-playerHeight {
				hoveredPane = 0
			}

			if hoveredPane == 0 {
				if msg.Button == tea.MouseButtonWheelUp {
					if a.playlistTab == 0 || a.playlistTab == 2 {
						if a.cursor > 0 {
							a.cursor--
						} else if a.cursor == 0 && a.playlistTab == 0 && a.currentPlaylistURI != "" {
							a.cursor = -1
						} else if a.cursor == -1 {
							// Stay at -1
						} else {
							a.cursor = 0
						}
					} else {
						numCols := a.width / 24
						if numCols < 1 {
							numCols = 1
						}
						if a.cursor >= numCols {
							a.cursor -= numCols
						} else {
							a.cursor = 0
						}
					}
				} else { // MouseButtonWheelDown
					if a.playlistTab == 0 || a.playlistTab == 2 {
						maxItems := 0
						if a.playlistTab == 0 && a.currentTracks != nil {
							maxItems = len(a.currentTracks.Items)
						} else if a.playlistTab == 2 && a.searchResults != nil && a.searchResults.Tracks != nil {
							maxItems = len(a.searchResults.Tracks.Tracks)
						}

						if a.cursor < maxItems-1 {
							a.cursor++
						} else if a.cursor == -1 && maxItems > 0 {
							a.cursor = 0
						}
					} else {
						numCols := a.width / 24
						if numCols < 1 {
							numCols = 1
						}
						maxItems := 0
						if a.playlists != nil {
							maxItems = len(a.playlists.Playlists)
						}

						if a.cursor+numCols < maxItems {
							a.cursor += numCols
						}
					}
				}
			} else if hoveredPane == 1 {
				maxLen := len(a.recent)
				if a.topTab == 1 && a.queue != nil {
					maxLen = len(a.queue.Items)
					if a.queue.CurrentlyPlaying.URI != "" {
						maxLen++
					}
				}
				if msg.Button == tea.MouseButtonWheelUp {
					if a.queueCursor > 0 {
						a.queueCursor--
					}
				} else {
					if a.queueCursor < maxLen-1 {
						a.queueCursor++
					}
				}
			}
			return a, nil
		}

		if msg.Action == tea.MouseActionRelease {

			if y >= searchHeight && y < searchHeight+queueHeight {
				if a.focusedPane != 1 {
					a.focusedPane = 1
					a.search.TextInput.Blur()
				}

				relY := y - searchHeight
				if relY == 0 { // Clicked the tabs area
					startX := (a.width - 2 - 29) / 2
					if x >= startX && x < startX+19 {
						a.topTab = 0
						a.queueCursor = 0
					} else if x >= startX+20 && x < startX+29 {
						a.topTab = 1
						a.queueCursor = 0
					}
				} else if relY >= 1 && relY < queueHeight-1 {
					// Clicked a queue item box
					numItems := a.width / 16
					if numItems < 1 {
						numItems = 1
					}
					if numItems > 10 {
						numItems = 10
					}

					rowWidth := numItems * 16
					startX := (a.width - 2 - rowWidth) / 2

					if x >= startX && x < startX+rowWidth {
						boxIndex := (x - startX) / 16

						startIndex := 0
						if a.queueCursor >= numItems {
							startIndex = a.queueCursor - numItems + 1
						}
						actualIndex := startIndex + boxIndex

						var maxLen int
						if a.topTab == 0 {
							maxLen = len(a.recent)
						} else {
							if a.queue != nil {
								maxLen = len(a.queue.Items)
								if a.queue.CurrentlyPlaying.URI != "" {
									maxLen++
								}
							}
						}

						if actualIndex >= 0 && actualIndex < maxLen {
							// Focus the item
							a.queueCursor = actualIndex

							// Double click detection
							now := time.Now()
							isDoubleClick := time.Since(a.lastClickTime) < 500*time.Millisecond && a.lastClickPane == 1 && a.lastClickIdx == actualIndex
							a.lastClickTime = now
							a.lastClickPane = 1
							a.lastClickIdx = actualIndex

							if isDoubleClick {
								if a.topTab == 0 && len(a.recent) > 0 {
									trackURI := a.recent[a.queueCursor].Track.URI
									cmds = append(cmds, playTrack(a.client, trackURI))
								} else if a.topTab == 1 && a.queue != nil {
									if actualIndex == 0 && a.queue.CurrentlyPlaying.URI != "" {
										cmds = append(cmds, playTrack(a.client, a.queue.CurrentlyPlaying.URI))
									} else {
										offset := 0
										if a.queue.CurrentlyPlaying.URI != "" {
											offset = 1
										}
										cmds = append(cmds, playTrack(a.client, a.queue.Items[actualIndex-offset].URI))
									}
								}
							}
						}
					}
				}
				return a, tea.Batch(cmds...)
			}

			if y >= searchHeight+queueHeight && y < topHeight {
				// Clicked the playlist tabs area
				startX := (a.width - 2 - 59) / 2
				if x >= startX && x < startX+16 {
					a.playlistTab = 0
					a.cursor = 0
				} else if x >= startX+21 && x < startX+36 {
					a.playlistTab = 1
					a.cursor = 0
				} else if x >= startX+41 && x < startX+59 {
					a.playlistTab = 2
					a.cursor = 0
				}
				return a, tea.Batch(cmds...)
			}

			if y >= topHeight && y < a.height-playerHeight {
				if a.focusedPane != 0 {
					a.focusedPane = 0
					a.search.TextInput.Blur()
				}
				relY := y - topHeight

				playBtnHeight := 0
				if a.playlistTab == 0 && a.currentPlaylistURI != "" {
					playButtonStr := lipgloss.NewStyle().
						Padding(0, 1).
						Bold(true).
						MarginBottom(1).
						Render("▶ PLAY PLAYLIST")
					playBtnHeight = lipgloss.Height(playButtonStr)
				}

				if relY < playBtnHeight {
					a.cursor = -1

					now := time.Now()
					isDoubleClick := time.Since(a.lastClickTime) < 500*time.Millisecond && a.lastClickPane == 0 && a.lastClickIdx == -1
					a.lastClickTime = now
					a.lastClickPane = 0
					a.lastClickIdx = -1

					if isDoubleClick && a.currentPlaylistURI != "" {
						cmds = append(cmds, playPlaylist(a.client, a.currentPlaylistURI))
					}
					return a, tea.Batch(cmds...)
				}

				rowWidth := a.width - 4
				startX := 2
				rowHeight := 4

				maxRows := (a.height - topHeight - playerHeight - playBtnHeight) / rowHeight
				if maxRows <= 0 {
					maxRows = 1
				}

				clickedRow := (relY - playBtnHeight) / rowHeight

				if x >= startX && x < startX+rowWidth && clickedRow >= 0 && clickedRow < maxRows {
					var maxLen int
					var actualIndex int

					// Single column list
					c := a.cursor
					if c < 0 {
						c = 0
					}
					startRow := (c / maxRows) * maxRows
					actualIndex = startRow + clickedRow

					if a.playlistTab == 0 && a.currentTracks != nil {
						maxLen = len(a.currentTracks.Items)
					} else if a.playlistTab == 2 && a.searchResults != nil && a.searchResults.Tracks != nil {
						maxLen = len(a.searchResults.Tracks.Tracks)
					} else if a.playlistTab == 1 && a.playlists != nil {
						maxLen = len(a.playlists.Playlists)
					}

					if actualIndex >= 0 && actualIndex < maxLen {
						a.cursor = actualIndex

						// Double click detection
						now := time.Now()
						isDoubleClick := time.Since(a.lastClickTime) < 500*time.Millisecond && a.lastClickPane == 0 && a.lastClickIdx == actualIndex
						a.lastClickTime = now
						a.lastClickPane = 0
						a.lastClickIdx = actualIndex

						if isDoubleClick {
							if a.playlistTab == 0 {
								if a.cursor == -1 && a.currentPlaylistURI != "" {
									cmds = append(cmds, playPlaylist(a.client, a.currentPlaylistURI))
								} else if a.currentTracks != nil && actualIndex >= 0 && actualIndex < len(a.currentTracks.Items) {
									trackURI := a.currentTracks.Items[actualIndex].Track.Track.URI
									cmds = append(cmds, playTrack(a.client, trackURI))
								}
							} else if a.playlistTab == 2 {
								if a.searchResults != nil && a.searchResults.Tracks != nil && actualIndex >= 0 && actualIndex < len(a.searchResults.Tracks.Tracks) {
									trackURI := a.searchResults.Tracks.Tracks[actualIndex].URI
									cmds = append(cmds, playTrack(a.client, trackURI))
								}
							} else {
								if a.playlists != nil && actualIndex >= 0 && actualIndex < len(a.playlists.Playlists) {
									cmds = append(cmds, fetchPlaylist(a.client, a.playlists.Playlists[actualIndex].URI))
								}
							}
						}
					}
				}
				return a, tea.Batch(cmds...)
			}

			if y >= a.height-playerHeight {
				if a.state != nil {
					// Allow toggling play/pause by clicking on the player bar area
					cmds = append(cmds, togglePlayPause(a.client, a.state.Playing))
				}
				return a, tea.Batch(cmds...)
			}
		}
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height - 1
	}

	// Always trigger search blink update even if unfocused
	// unless explicitly handled by the key branch above (it handles it too)
	// We'll let textinput update internally for blink msgs
	if _, ok := msg.(tea.KeyMsg); !ok {
		cmd := a.search.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

func (a App) View() string {
	if a.width == 0 || a.height <= 0 {
		return "Initializing..."
	}

	if a.loading {
		return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, lipgloss.JoinHorizontal(lipgloss.Center, a.spinner.View(), " Loading Spotify Data..."))
	}
	if a.err != nil {
		return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, "Error: "+a.err.Error())
	}

	searchStr := a.search.View(a.width)

	// Add styling if focused
	if a.focusedPane == 2 {
		searchStr = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).BorderForeground(lipgloss.Color("205")).Render(searchStr)
	}

	isQueueFocused := a.focusedPane == 1
	queueStr := NewQueue(a.queue, a.queueCursor, isQueueFocused).View(a.width)
	tabsStr := NewTabs(a.playlistTab).View(a.width)
	playerStr := NewPlayer(a.state, a.devices).View(a.width)

	statusStr := ""
	if a.statusMsg != "" {
		statusStr = lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Bold(true).
			Width(a.width).
			Align(lipgloss.Center).
			Render(a.statusMsg)
	}

	topHeight := lipgloss.Height(searchStr) + lipgloss.Height(queueStr) + lipgloss.Height(tabsStr)
	playerHeight := lipgloss.Height(playerStr) + lipgloss.Height(statusStr)

	playlistHeight := a.height - topHeight - playerHeight
	if playlistHeight < 0 {
		playlistHeight = 0
	}

	isPlaylistFocused := a.focusedPane == 0
	var searchTracks *spotify.FullTrackPage
	if a.searchResults != nil {
		searchTracks = a.searchResults.Tracks
	}

	var mainView string
	if a.playlistTab == 2 {
		mainView = NewPlaylist(a.playlistTab, nil, nil, searchTracks, a.cursor, isPlaylistFocused, "").View(a.width, playlistHeight)
	} else if a.playlistTab == 0 {
		mainView = NewPlaylist(a.playlistTab, a.currentTracks, nil, nil, a.cursor, isPlaylistFocused, string(a.currentPlaylistURI)).View(a.width, playlistHeight)
	} else {
		mainView = NewPlaylist(a.playlistTab, nil, a.playlists, nil, a.cursor, isPlaylistFocused, "").View(a.width, playlistHeight)
	}

	mainView = lipgloss.JoinVertical(lipgloss.Left, searchStr, queueStr, tabsStr, mainView, statusStr, NewPlayer(a.state, a.devices).View(a.width))

	if a.showDevices {
		modalStr := renderDeviceModal(a.devices, a.deviceCursor, a.width, a.height)
		return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, modalStr)
	}

	return AppendImgOverlay(mainView, a.height)
}
