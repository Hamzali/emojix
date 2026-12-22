package emojix

import (
	"net/http"
	"regexp"
)

var previewFetcher = regexp.MustCompile(`(?i)^WhatsApp/|facebookexternalhit|TwitterBot|TelegramBot|Slackbot|Discordbot|LinkedInBot|SkypeUriPreview`)

func (e *webServer) orLinkPreview(page http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if previewFetcher.MatchString(r.UserAgent()) {
			w.Header().Set("Cache-Control", "no-store")
			render(w, http.StatusOK, e.view.preview, "preview.gohtml", siteOrigin(r))
			return
		}
		page(w, r)
	}
}
