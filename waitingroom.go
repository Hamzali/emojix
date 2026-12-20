package emojix

import (
	"emojix/usecase"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"rsc.io/qr"
)

// Invite is how others get into the game. It is empty when the page was opened
// at an address that only works on this computer.
type Invite struct {
	URL string
	QR  QRCode
}

// QRCode is drawn as one SVG path in a square of Size modules.
type QRCode struct {
	Size int
	Path string
}

const qrMargin = 4 // light modules around the code, which scanners need

func newInvite(r *http.Request, gameID string) Invite {
	if onlyThisComputer(r.Host) {
		return Invite{}
	}
	scheme := "http"
	// The proxy in front of us talks http to us, but maybe https to the player.
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(proto), "https") {
		scheme = "https"
	}
	link := scheme + "://" + r.Host + "/game/" + url.PathEscape(gameID)
	code, err := newQRCode(link)
	if err != nil {
		log.Printf("no QR code: %v", err) // e.g. an absurdly long host; the link is enough
	}
	return Invite{URL: link, QR: code}
}

func onlyThisComputer(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func newQRCode(text string) (QRCode, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return QRCode{}, err
	}
	var path strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			start := x
			for code.Black(x, y) { // false outside the code
				x++
			}
			if n := x - start; n > 0 {
				fmt.Fprintf(&path, "M%d %dh%dv1h%dz", start+qrMargin, y+qrMargin, n, -n)
			}
		}
	}
	return QRCode{Size: code.Size + 2*qrMargin, Path: path.String()}, nil
}

func (e *webServer) StartGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	err = e.emojixUsecase.StartGame(r.Context(), gameID, session.UserID)
	// The game page deals with both: it says that players are missing, and seats
	// whoever lost the seat, e.g. a phone that was offline for a while.
	if err != nil && !errors.Is(err, usecase.ErrNeedPlayers) && !errors.Is(err, usecase.ErrUserNotInGame) {
		e.handleError(w, err, "failed to start game")
		return
	}
	http.Redirect(w, r, "/game/"+url.PathEscape(gameID), http.StatusSeeOther)
}
