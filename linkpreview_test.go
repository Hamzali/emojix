package emojix

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"
)

func TestOpeningAGameLink_SeatsPeopleButNotPreviewFetchers(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	game := w.player().newGame()
	open := func(path, agent string) (page string, cookies, newPlayers int) {
		t.Helper()
		const seats = `SELECT (SELECT COUNT(*) FROM users) + (SELECT COUNT(*) FROM players)`
		before := queryInt(t, w.db, seats)
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := http.NewRequest("GET", w.ts.URL+path, nil)
		r.Header.Set("User-Agent", agent)
		resp, err := (&http.Client{Jar: jar}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s for %s: status %d, %v", path, agent, resp.StatusCode, err)
		}
		site, _ := url.Parse(w.ts.URL)
		return string(body), len(jar.Cookies(site)), queryInt(t, w.db, seats) - before
	}

	for _, agent := range []string{
		"WhatsApp/2.23.20.0 A",
		"WhatsApp/2",
		"TelegramBot (like TwitterBot)",
		"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)",
		"Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)",
		"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_11_1) AppleWebKit/601.2.4 (KHTML, like Gecko) Version/9.0.1 Safari/601.2.4 facebookexternalhit/1.1 Facebot Twitterbot/1.0",
		"Mozilla/5.0 (Windows NT 6.1; WOW64) SkypeUriPreview Preview/0.5 skype-url-preview@microsoft.com",
		"LinkedInBot/1.0 (compatible; Mozilla/5.0; Apache-HttpClient +http://www.linkedin.com)",
	} {
		for _, path := range []string{game, game + "/join", "/"} {
			page, cookies, newPlayers := open(path, agent)
			wantOnPage(t, path+" for "+agent, page, `<meta property="og:title"`, `<meta property="og:description"`, `content="`+w.ts.URL+`/static/asset/og.png"`)
			if cookies != 0 || newPlayers != 0 {
				t.Errorf("%s for %s: %d cookies, %d new rows, want none", path, agent, cookies, newPlayers)
			}
		}
	}

	const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148"
	for _, agent := range []string{
		"",
		phone + " Safari/604.1",
		"Mozilla/5.0 (Linux; Android 11; CUBOT X50) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
		phone + " WhatsApp/2.24.20.0",
		phone + " [FBAN/FBIOS;FBAV/485.0;FBDV/iPhone15,2]",
		phone + " Twitter for iPhone/10.60",
		phone + " [LinkedInApp]/9.30",
		"Mozilla/5.0 (Linux; Android 14; K; wv) AppleWebKit/537.36 Chrome/130.0 Mobile Safari/537.36 Telegram-Android/11.3.3",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/130.0 Slack/4.40 discord/0.0.70 Electron/33.0 Safari/537.36",
	} {
		if _, cookies, newPlayers := open(game, agent); cookies != 1 || newPlayers != 2 {
			t.Errorf("%q: %d cookies, %d new rows, want a session, a user and a seat", agent, cookies, newPlayers)
		}
	}
}
