package emojix

import (
	"emojix/usecase"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"

	"rsc.io/qr"
)

type Invite struct {
	URL string
	QR  QRCode
}

type QRCode struct {
	Size    int
	SVGPath string
}

const qrQuietZone = 4

func newInvite(r *http.Request, gameID string) Invite {
	if onlyThisComputer(r.Host) {
		return Invite{}
	}
	link := siteOrigin(r) + gameURL(gameID)
	code, err := newQRCode(link)
	if err != nil {
		log.Printf("no QR code: %v", err)
	}
	return Invite{URL: link, QR: code}
}

func siteOrigin(r *http.Request) string {
	scheme := "http"
	playersProto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(playersProto), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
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
			for x < code.Size && code.Black(x, y) {
				x++
			}
			if n := x - start; n > 0 {
				fmt.Fprintf(&path, "M%d %dh%dv1h%dz", start+qrQuietZone, y+qrQuietZone, n, -n)
			}
		}
	}
	return QRCode{Size: code.Size + 2*qrQuietZone, SVGPath: path.String()}, nil
}

func (e *webServer) StartGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	err = e.emojixUsecase.StartGame(r.Context(), gameID, session.UserID)
	gamePageSolvesIt := errors.Is(err, usecase.ErrNeedPlayers) || errors.Is(err, usecase.ErrUserNotInGame)
	if err != nil && !gamePageSolvesIt {
		e.handleError(w, err, "failed to start game")
		return
	}
	http.Redirect(w, r, gameURL(gameID), http.StatusSeeOther)
}
