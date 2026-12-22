package emojix

import (
	"net/http"
	"regexp"
	"strings"
)

var bot = regexp.MustCompile(`(?i)^WhatsApp/|facebookexternalhit|SkypeUriPreview|[^u]bot\b|crawler|spider|InspectionTool|Slurp|ImgProxy|Iframely`)

func isBot(r *http.Request) bool { return bot.MatchString(r.UserAgent()) }

func isBrowser(r *http.Request) bool {
	return !isBot(r) && strings.Contains(r.Header.Get("Accept"), "text/html")
}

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
