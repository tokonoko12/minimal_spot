package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-sixel"
	"github.com/nfnt/resize"
)

// ─── state ───────────────────────────────────────────────────────────────────

var (
	imageCache     = make(map[string]string)
	cacheMutex     sync.Mutex
	Program        *tea.Program
	kittySupported = detectKitty()
	sixelSupported = detectSixel()

	kittyIDs       = make(map[string]uint32)
	kittyIDMu      sync.Mutex
	kittyIDCounter uint32 = 1
)

type ImageLoadedMsg struct{}

// ─── detection ───────────────────────────────────────────────────────────────

func detectKitty() bool {
	switch os.Getenv("KITTY") {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	}
	return os.Getenv("KITTY_WINDOW_ID") != ""
}

func detectSixel() bool {
	switch os.Getenv("SIXEL") {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	}
	term := os.Getenv("TERM")
	tp := os.Getenv("TERM_PROGRAM")
	if tp == "WezTerm" || tp == "iTerm.app" || tp == "contour" {
		return true
	}
	if strings.Contains(term, "foot") || strings.Contains(term, "mlterm") || strings.Contains(term, "contour") {
		return true
	}
	return os.Getenv("VTE_VERSION") != "" || os.Getenv("XTERM_VERSION") != ""
}

// ─── helpers ──────────────────────────────────────────────────────────────────

func kittyID(key string) uint32 {
	kittyIDMu.Lock()
	defer kittyIDMu.Unlock()
	if id, ok := kittyIDs[key]; ok {
		return id
	}
	id := kittyIDCounter
	kittyIDCounter++
	kittyIDs[key] = id
	return id
}

func fetchImage(url string) (image.Image, error) {
	c := http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bad status: %s", resp.Status)
	}
	img, _, err := image.Decode(resp.Body)
	return img, err
}

// ─── ANSI half-block renderer ─────────────────────────────────────────────────

func FetchAndBlockize(url string, width, height uint) string {
	if url == "" {
		return ""
	}
	key := fmt.Sprintf("%dx%d-%s", width, height, url)
	cacheMutex.Lock()
	if v, ok := imageCache[key]; ok {
		cacheMutex.Unlock()
		return v
	}
	if _, pending := imageCache[key+"_pending"]; !pending {
		imageCache[key+"_pending"] = ""
		go func() {
			img, err := fetchImage(url)
			if err != nil {
				cacheMutex.Lock()
				delete(imageCache, key+"_pending")
				cacheMutex.Unlock()
				return
			}
			img = resize.Resize(width, height, img, resize.Lanczos3)
			b := img.Bounds()

			var sb strings.Builder
			for y := b.Min.Y; y < b.Max.Y; y += 2 {
				for x := b.Min.X; x < b.Max.X; x++ {
					cT := img.At(x, y)
					rT, gT, bT, _ := cT.RGBA()
					top := lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", rT>>8, gT>>8, bT>>8))
					st := lipgloss.NewStyle().Foreground(top)
					if y+1 < b.Max.Y {
						cB := img.At(x, y+1)
						rB, gB, bB, _ := cB.RGBA()
						st = st.Background(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", rB>>8, gB>>8, bB>>8)))
					}
					sb.WriteString(st.Render("▀"))
				}
				sb.WriteRune('\n')
			}
			result := strings.TrimRight(sb.String(), "\n")

			cacheMutex.Lock()
			imageCache[key] = result
			delete(imageCache, key+"_pending")
			cacheMutex.Unlock()

			if Program != nil {
				Program.Send(ImageLoadedMsg{})
			}
		}()
	}
	cacheMutex.Unlock()
	return ""
}

// ─── Kitty renderer ───────────────────────────────────────────────────────────

// kittyTransmitAPC builds APC transmission sequences for url at charW×charH cells.
// It always includes the image data (cached in memory) so kitty always has the
// latest copy — required since a=d may have cleared previous transmissions.
func kittyTransmitAPC(url string, charW, charH int) (id uint32, seq string) {
	const cellPxW, cellPxH = 8, 16
	pixW, pixH := charW*cellPxW, charH*cellPxH

	key := fmt.Sprintf("kitty-%dx%d-%s", charW, charH, url)
	id = kittyID(key)

	cacheKey := fmt.Sprintf("kitty-apc-%dx%d-%s", charW, charH, url)
	cacheMutex.Lock()
	cached, ok := imageCache[cacheKey]
	if !ok {
		if _, pending := imageCache[cacheKey+"_pending"]; !pending {
			imageCache[cacheKey+"_pending"] = ""
			go func() {
				img, err := fetchImage(url)
				if err != nil {
					cacheMutex.Lock()
					delete(imageCache, cacheKey+"_pending")
					cacheMutex.Unlock()
					return
				}
				img = resize.Resize(uint(pixW), uint(pixH), img, resize.Lanczos3)
				b := img.Bounds()
				rgba := make([]byte, b.Dx()*b.Dy()*4)
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						r, g, bv, a := img.At(x, y).RGBA()
						i := ((y-b.Min.Y)*b.Dx() + (x - b.Min.X)) * 4
						rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = byte(r>>8), byte(g>>8), byte(bv>>8), byte(a>>8)
					}
				}
				encoded := base64.StdEncoding.EncodeToString(rgba)

				var sb strings.Builder
				const chunk = 4096
				for i := 0; i < len(encoded); i += chunk {
					end := i + chunk
					more := 1
					if end >= len(encoded) {
						end = len(encoded)
						more = 0
					}
					if i == 0 {
						fmt.Fprintf(&sb, "\x1b_Ga=T,f=32,s=%d,v=%d,i=%d,m=%d,q=2;%s\x1b\\",
							pixW, pixH, id, more, encoded[i:end])
					} else {
						fmt.Fprintf(&sb, "\x1b_Gm=%d,q=2;%s\x1b\\", more, encoded[i:end])
					}
				}
				res := sb.String()
				cacheMutex.Lock()
				imageCache[cacheKey] = res
				delete(imageCache, cacheKey+"_pending")
				cacheMutex.Unlock()

				if Program != nil {
					Program.Send(ImageLoadedMsg{})
				}
			}()
		}
	}
	cacheMutex.Unlock()

	return id, cached
}

// ─── OSC marker approach ─────────────────────────────────────────────────────
//
// FetchArt in kitty mode returns a zero-width OSC marker (ignored by lipgloss)
// followed by blank spaces that lipgloss uses for sizing. After App.View() builds
// the complete frame, AppendKittyOverlay scans for markers, computes each image's
// terminal (row, col), and appends cursor-positioning + Kitty a=p sequences.

const kittyOSC = "\x1b]7701;" // private OSC number

func kittyMarker(url string, charW, charH int) string {
	// base64-encode the URL so it never contains our delimiter chars
	u64 := base64.StdEncoding.EncodeToString([]byte(url))
	osc := fmt.Sprintf("%sw=%d;h=%d;u=%s\x07", kittyOSC, charW, charH, u64)
	// blank spacer for lipgloss measurement
	row := strings.Repeat(" ", charW)
	rows := make([]string, charH)
	for i := range rows {
		rows[i] = row
	}
	return osc + strings.Join(rows, "\n")
}

type kittyImgPos struct {
	URL   string
	Row   int // 0-indexed terminal line from top of frame
	Col   int // 0-indexed terminal column
	CharW int
	CharH int
}

func parseKittyMarkers(frame string) []kittyImgPos {
	var out []kittyImgPos
	for lineNum, line := range strings.Split(frame, "\n") {
		idx := strings.Index(line, kittyOSC)
		if idx < 0 {
			continue
		}
		col := lipgloss.Width(line[:idx])
		rest := line[idx+len(kittyOSC):]
		end := strings.IndexByte(rest, '\x07')
		if end < 0 {
			continue
		}
		content := rest[:end]
		var charW, charH int
		var urlB64 string
		for _, part := range strings.Split(content, ";") {
			if strings.HasPrefix(part, "w=") {
				charW, _ = strconv.Atoi(part[2:])
			} else if strings.HasPrefix(part, "h=") {
				charH, _ = strconv.Atoi(part[2:])
			} else if strings.HasPrefix(part, "u=") {
				urlB64 = part[2:]
			}
		}
		if urlB64 == "" || charW == 0 || charH == 0 {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(urlB64)
		if err != nil {
			continue
		}
		out = append(out, kittyImgPos{
			URL: string(b), Row: lineNum, Col: col, CharW: charW, CharH: charH,
		})
	}
	return out
}

// AppendKittyOverlay post-processes the bubbletea frame: finds OSC image markers,
// emits Kitty APC transmission + placement sequences at the correct terminal coords,
// AppendImgOverlay post-processes the bubbletea frame: finds OSC image markers,
// emits the appropriate image sequences (Kitty or Sixel) at the correct terminal
// coordinates, then restores the cursor to the frame bottom.
func AppendImgOverlay(frame string, frameHeight int) string {
	if !kittySupported && !sixelSupported {
		return frame
	}
	placements := parseKittyMarkers(frame)
	if len(placements) == 0 {
		return frame
	}
	var sb strings.Builder
	sb.WriteString(frame)

	const cellPxW, cellPxH = 8, 16

	for _, p := range placements {
		// Move cursor to image top-left (1-indexed)
		fmt.Fprintf(&sb, "\x1b[%d;%dH", p.Row+1, p.Col+1)
		if kittySupported {
			id, transmit := kittyTransmitAPC(p.URL, p.CharW, p.CharH)
			if transmit != "" {
				sb.WriteString(transmit)
				fmt.Fprintf(&sb, "\x1b_Ga=p,i=%d,c=%d,r=%d,q=2\x1b\\", id, p.CharW, p.CharH)
			}
		} else {
			// Sixel: encode at pixel dimensions and output at cursor
			seq := FetchAndRenderSixel(p.URL, p.CharW*cellPxW, p.CharH*cellPxH)
			if seq != "" {
				sb.WriteString(seq)
			}
		}
	}
	// Restore cursor to bottom of frame
	fmt.Fprintf(&sb, "\x1b[%d;1H", frameHeight+1)
	return sb.String()
}

// ─── Sixel renderer (not layout-safe — for future direct-render use) ──────────

func FetchAndRenderSixel(url string, pixelW, pixelH int) string {
	if url == "" {
		return ""
	}
	key := fmt.Sprintf("sixel-%dx%d-%s", pixelW, pixelH, url)
	cacheMutex.Lock()
	if v, ok := imageCache[key]; ok {
		cacheMutex.Unlock()
		return v
	}
	if _, pending := imageCache[key+"_pending"]; !pending {
		imageCache[key+"_pending"] = ""
		go func() {
			img, err := fetchImage(url)
			if err != nil {
				cacheMutex.Lock()
				delete(imageCache, key+"_pending")
				cacheMutex.Unlock()
				return
			}
			img = resize.Resize(uint(pixelW), uint(pixelH), img, resize.Lanczos3)
			var buf bytes.Buffer
			enc := sixel.NewEncoder(&buf)
			enc.Width = pixelW
			enc.Height = pixelH
			if err := enc.Encode(img); err != nil {
				cacheMutex.Lock()
				delete(imageCache, key+"_pending")
				cacheMutex.Unlock()
				return
			}
			result := buf.String()
			cacheMutex.Lock()
			imageCache[key] = result
			delete(imageCache, key+"_pending")
			cacheMutex.Unlock()

			if Program != nil {
				Program.Send(ImageLoadedMsg{})
			}
		}()
	}
	cacheMutex.Unlock()
	return ""
}

// ─── public API ──────────────────────────────────────────────────────────────

func IsKittySupported() bool { return kittySupported }
func IsSixelSupported() bool { return sixelSupported }

// FetchArt returns image art for the given URL sized to charW×charH terminal cells.
//
//   - Kitty or Sixel mode: returns a zero-width OSC marker + blank spaces.
//     Call AppendImgOverlay on the final frame to inject actual images.
//   - ANSI fallback: returns ANSI half-block pixel art (always layout-safe).
//
// Priority: ANSI=1 override > Kitty > Sixel > ANSI fallback.
func FetchArt(url string, charW, charH int) string {
	if url == "" {
		return ""
	}
	// ANSI=1 forces ANSI half-block mode regardless of terminal capabilities
	switch os.Getenv("ANSI") {
	case "1", "true", "yes":
		return FetchAndBlockize(url, uint(charW), uint(charH*2))
	}
	if kittySupported || sixelSupported {
		return kittyMarker(url, charW, charH)
	}
	return FetchAndBlockize(url, uint(charW), uint(charH*2))
}
