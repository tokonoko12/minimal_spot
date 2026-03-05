package spotifyapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

const redirectURI = "http://127.0.0.1:8888/callback"
const tokenFile = "token.json"

var (
	auth  *spotifyauth.Authenticator
	state = "spotify_tui_state"
)

// saveTokenToFile saves a token securely to a file path.
func saveTokenToFile(file string, token *oauth2.Token) error {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("unable to cache oauth token: %v", err)
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(token)
}

// getTokenFromFile retrieves a token from a local file.
func getTokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

func InitAuth() (*spotify.Client, error) {
	clientID := os.Getenv("SPOTIFY_ID")
	clientSecret := os.Getenv("SPOTIFY_SECRET")

	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("SPOTIFY_ID and SPOTIFY_SECRET environment variables must be set")
	}

	auth = spotifyauth.New(spotifyauth.WithRedirectURL(redirectURI), spotifyauth.WithScopes(
		spotifyauth.ScopeUserReadPlaybackState,
		spotifyauth.ScopeUserModifyPlaybackState,
		spotifyauth.ScopeUserReadCurrentlyPlaying,
		spotifyauth.ScopeUserReadRecentlyPlayed,
		spotifyauth.ScopeStreaming,
		spotifyauth.ScopePlaylistReadPrivate,
		spotifyauth.ScopePlaylistReadCollaborative,
	), spotifyauth.WithClientID(clientID), spotifyauth.WithClientSecret(clientSecret))

	tok, err := getTokenFromFile(tokenFile)
	if err == nil {
		// Found token, returning authenticated client
		client := spotify.New(auth.Client(context.Background(), tok))
		return client, nil
	}

	url := auth.AuthURL(state)
	fmt.Println("Please log in to Spotify by visiting the following page in your browser:")
	fmt.Println(url)
	fmt.Println()
	fmt.Println("After authenticating, your browser will redirect to a missing page starting with http://127.0.0.1:8888/callback")
	fmt.Println("Please copy that ENTIRE redirect URL and paste it below:")
	fmt.Print("> ")

	reader := bufio.NewReader(os.Stdin)
	responseURL, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read input: %w", err)
	}

	responseURL = strings.TrimSpace(responseURL)
	req, err := http.NewRequest("GET", responseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	tok, err = auth.Token(context.Background(), state, req)
	if err != nil {
		return nil, fmt.Errorf("couldn't get token: %w", err)
	}

	if st := req.FormValue("state"); st != state {
		return nil, fmt.Errorf("state mismatch: %s != %s", st, state)
	}

	_ = saveTokenToFile(tokenFile, tok)

	client := spotify.New(auth.Client(context.Background(), tok))
	return client, nil
}
