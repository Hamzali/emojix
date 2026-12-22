package emojix

import (
	"net/http"
	"regexp"
)

var bot = regexp.MustCompile(`(?i)^WhatsApp/|facebookexternalhit|SkypeUriPreview|bot\b|crawler|spider`)

func isBot(r *http.Request) bool { return bot.MatchString(r.UserAgent()) }

func (e *webServer) orLinkPreview(page http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isBot(r) {
			w.Header().Set("Cache-Control", "no-store")
			render(w, http.StatusOK, e.view.preview, "preview.gohtml", siteOrigin(r))
			return
		}
		page(w, r)
	}
}
