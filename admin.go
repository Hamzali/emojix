package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

func WithAdmin(admin usecase.AdminUsecase) Option {
	return func(e *webServer) { e.admin = admin }
}

func (e *webServer) adminRoutes(mux *http.ServeMux) {
	page := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, e.adminEnabled(h)) }
	page("GET /admin", e.AdminLists)
	page("POST /admin/login", e.AdminLogin)
	page("POST /admin/logout", e.AdminLogout)
	page("POST /admin/lists", e.adminPage(e.AdminCreateList))
	page("GET /admin/lists/{id}", e.adminPage(e.AdminList))
	page("POST /admin/lists/{id}", e.adminPage(e.AdminUpdateList))
	page("POST /admin/lists/{id}/words", e.adminPage(e.AdminAddWords))
	page("POST /admin/words/{id}", e.adminPage(e.AdminUpdateWord))
	page("GET /admin/", http.NotFound)

	api := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, e.adminEnabled(e.adminAPI(h))) }
	api("GET /api/admin/lists", e.APILists)
	api("POST /api/admin/lists", e.APICreateList)
	api("PATCH /api/admin/lists/{id}", e.APIUpdateList)
	api("GET /api/admin/lists/{id}/words", e.APIWords)
	api("POST /api/admin/lists/{id}/words", e.APIAddWords)
	api("PATCH /api/admin/words/{id}", e.APIUpdateWord)
	api("DELETE /api/admin/words/{id}", e.APIRemoveWord)
	api("GET /api/admin/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, apiError{"There is nothing here."})
	})
}

func (e *webServer) adminEnabled(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if e.admin == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

func adminError(err error) (int, string) {
	var content usecase.ContentError
	switch {
	case errors.As(err, &content):
		return http.StatusUnprocessableEntity, content.Error()
	case errors.Is(err, usecase.ErrListNotFound):
		return http.StatusNotFound, "There is no such list."
	case errors.Is(err, usecase.ErrWordNotFound):
		return http.StatusNotFound, "There is no such word."
	case errors.Is(err, usecase.ErrWrongPassword):
		return http.StatusUnauthorized, "Wrong password."
	case errors.Is(err, usecase.ErrTooFast):
		return http.StatusTooManyRequests, "Too many wrong passwords. Wait a few seconds and try again."
	case errors.Is(err, usecase.ErrMessageTooLong):
		return http.StatusRequestEntityTooLarge, "That's too much at once. Send it in parts."
	case errors.Is(err, errBadJSON):
		return http.StatusBadRequest, errBadJSON.Error()
	case errors.Is(err, errBadForm):
		return http.StatusBadRequest, "That didn't come through, try again."
	}
	log.Printf("admin: %v", err)
	return http.StatusInternalServerError, "Something broke."
}

const adminCookieKey = "admin"

func (e *webServer) setAdminCookie(w http.ResponseWriter, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: adminCookieKey, Value: value,
		Path: "/admin", MaxAge: int(maxAge.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: os.Getenv("ENV") == "prod",
	})
}

func (e *webServer) isAdmin(r *http.Request) bool {
	c, err := r.Cookie(adminCookieKey)
	return err == nil && e.admin.ValidToken(c.Value)
}

type adminPageData struct {
	LoggedIn bool
	Error    string
	Lists    []adminListRow
	List     model.WordList
	Words    []model.Word
	Members  []string
	MixTitle string
	NewWords string
	MaxWords int
}

type adminListRow struct {
	model.WordList
	MixTitle string
}

func (e *webServer) renderAdmin(w http.ResponseWriter, status int, data adminPageData) {
	data.MaxWords = usecase.MaxOwnWords
	e.renderPage(w, status, e.view.admin, data)
}

func (e *webServer) adminPage(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !e.isAdmin(r) {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/admin", http.StatusFound)
				return
			}
			e.renderAdmin(w, http.StatusUnauthorized, adminPageData{Error: "Log in again, then repeat that."})
			return
		}
		if r.Method == http.MethodPost {
			if err := parseForm(r); err != nil {
				status, msg := adminError(err)
				e.renderAdmin(w, status, adminPageData{LoggedIn: true, Error: msg})
				return
			}
		}
		next(w, r)
	}
}

func (e *webServer) AdminLogin(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(r); err != nil {
		status, msg := adminError(err)
		e.renderAdmin(w, status, adminPageData{Error: msg})
		return
	}
	if err := e.admin.CheckPassword(r.PostForm.Get("password"), client(r)); err != nil {
		status, msg := adminError(err)
		e.renderAdmin(w, status, adminPageData{Error: msg})
		return
	}
	e.setAdminCookie(w, e.admin.Token(), usecase.AdminTokenLife)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (e *webServer) AdminLogout(w http.ResponseWriter, r *http.Request) {
	e.setAdminCookie(w, "", -time.Second)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (e *webServer) AdminLists(w http.ResponseWriter, r *http.Request) {
	if !e.isAdmin(r) {
		e.renderAdmin(w, http.StatusOK, adminPageData{})
		return
	}
	e.renderAdminLists(w, r, http.StatusOK, "")
}

func (e *webServer) renderAdminLists(w http.ResponseWriter, r *http.Request, status int, problem string) {
	lists, err := e.admin.Lists(r.Context())
	if err != nil {
		status, problem = adminError(err)
	}
	titles := map[string]string{}
	for _, l := range lists {
		titles[l.ID] = l.Title
	}
	rows := make([]adminListRow, 0, len(lists))
	for _, l := range lists {
		rows = append(rows, adminListRow{WordList: l, MixTitle: titles[l.MixID]})
	}
	e.renderAdmin(w, status, adminPageData{LoggedIn: true, Error: problem, Lists: rows})
}

func adminListURL(id string) string { return "/admin/lists/" + url.PathEscape(id) }

func (e *webServer) AdminCreateList(w http.ResponseWriter, r *http.Request) {
	list, err := e.admin.CreateList(r.Context(), r.PostForm.Get("title"))
	if err != nil {
		status, msg := adminError(err)
		e.renderAdminLists(w, r, status, msg)
		return
	}
	http.Redirect(w, r, adminListURL(list.ID), http.StatusSeeOther)
}

func (e *webServer) AdminList(w http.ResponseWriter, r *http.Request) {
	e.renderAdminList(w, r, r.PathValue("id"), http.StatusOK, "", "")
}

func (e *webServer) renderAdminList(w http.ResponseWriter, r *http.Request, id string, status int, problem, newWords string) {
	list, words, err := e.admin.List(r.Context(), id)
	if err != nil {
		status, msg := adminError(err)
		e.renderAdmin(w, status, adminPageData{LoggedIn: true, Error: msg})
		return
	}
	lists, err := e.admin.Lists(r.Context())
	if err != nil {
		status, problem = adminError(err)
	}
	data := adminPageData{LoggedIn: true, Error: problem, List: list, Words: words, NewWords: newWords}
	for _, l := range lists {
		if l.MixID == list.ID {
			data.Members = append(data.Members, l.Title)
		}
		if l.ID == list.MixID {
			data.MixTitle = l.Title
		}
	}
	e.renderAdmin(w, status, data)
}

func formChange(form url.Values, text string) (*string, *bool) {
	var value *string
	if form.Has(text) {
		v := form.Get(text)
		value = &v
	}
	var hidden *bool
	if form.Has("hidden") {
		h := form.Get("hidden") == "1"
		hidden = &h
	}
	return value, hidden
}

func (e *webServer) AdminUpdateList(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	title, hidden := formChange(r.PostForm, "title")
	if _, err := e.admin.UpdateList(r.Context(), id, usecase.ListChange{Title: title, Hidden: hidden}); err != nil {
		status, msg := adminError(err)
		e.renderAdminList(w, r, id, status, msg, "")
		return
	}
	http.Redirect(w, r, adminListURL(id), http.StatusSeeOther)
}

func lines(text string) []string {
	var words []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			words = append(words, line)
		}
	}
	return words
}

func (e *webServer) AdminAddWords(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	text := r.PostForm.Get("words")
	if _, err := e.admin.AddWords(r.Context(), id, lines(text)); err != nil {
		status, msg := adminError(err)
		e.renderAdminList(w, r, id, status, msg, text)
		return
	}
	http.Redirect(w, r, adminListURL(id), http.StatusSeeOther)
}

func (e *webServer) AdminUpdateWord(w http.ResponseWriter, r *http.Request) {
	listID := r.PostForm.Get("list-id")
	text, hidden := formChange(r.PostForm, "word")
	_, err := e.admin.UpdateWord(r.Context(), r.PathValue("id"), usecase.WordChange{Word: text, Hidden: hidden})
	switch {
	case err != nil && listID == "":
		status, msg := adminError(err)
		e.renderAdminLists(w, r, status, msg)
	case err != nil:
		status, msg := adminError(err)
		e.renderAdminList(w, r, listID, status, msg, "")
	case listID == "":
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	default:
		http.Redirect(w, r, adminListURL(listID), http.StatusSeeOther)
	}
}

type apiError struct {
	Error string `json:"error"`
}

type apiList struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Hidden bool   `json:"hidden"`
	Words  int    `json:"words"`
	Mix    string `json:"mix,omitempty"`
}

type apiWord struct {
	ID     string `json:"id"`
	ListID string `json:"list_id"`
	Word   string `json:"word"`
	Hidden bool   `json:"hidden"`
}

func toAPIList(l model.WordList) apiList {
	return apiList{ID: l.ID, Title: l.Title, Hidden: l.Hidden, Words: l.Words, Mix: l.MixID}
}

func toAPIWords(words []model.Word) []apiWord {
	out := make([]apiWord, 0, len(words))
	for _, w := range words {
		out = append(out, apiWord{ID: w.ID, ListID: w.ListID, Word: w.Word, Hidden: w.Hidden})
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeAPIError(w http.ResponseWriter, err error) {
	status, msg := adminError(err)
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="emojix admin"`)
	}
	writeJSON(w, status, apiError{msg})
}

func (e *webServer) adminAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		password, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="emojix admin"`)
			writeJSON(w, http.StatusUnauthorized, apiError{"Send the admin password as Authorization: Bearer <password>."})
			return
		}
		if err := e.admin.CheckPassword(password, client(r)); err != nil {
			writeAPIError(w, err)
			return
		}
		next(w, r)
	}
}

var errBadJSON = errors.New("That is not the JSON this expects.")

func readJSON(r *http.Request, into any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(into)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return usecase.ErrMessageTooLong
	}
	if err != nil {
		return errBadJSON
	}
	return nil
}

func (e *webServer) APILists(w http.ResponseWriter, r *http.Request) {
	lists, err := e.admin.Lists(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	out := make([]apiList, 0, len(lists))
	for _, l := range lists {
		out = append(out, toAPIList(l))
	}
	writeJSON(w, http.StatusOK, out)
}

func (e *webServer) APICreateList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
	}
	if err := readJSON(r, &body); err != nil {
		writeAPIError(w, err)
		return
	}
	list, err := e.admin.CreateList(r.Context(), body.Title)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPIList(list))
}

func (e *webServer) APIUpdateList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title  *string `json:"title"`
		Hidden *bool   `json:"hidden"`
	}
	if err := readJSON(r, &body); err != nil {
		writeAPIError(w, err)
		return
	}
	list, err := e.admin.UpdateList(r.Context(), r.PathValue("id"), usecase.ListChange{Title: body.Title, Hidden: body.Hidden})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIList(list))
}

func (e *webServer) APIWords(w http.ResponseWriter, r *http.Request) {
	_, words, err := e.admin.List(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIWords(words))
}

func (e *webServer) APIAddWords(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Words []string `json:"words"`
	}
	if err := readJSON(r, &body); err != nil {
		writeAPIError(w, err)
		return
	}
	words, err := e.admin.AddWords(r.Context(), r.PathValue("id"), body.Words)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPIWords(words))
}

func (e *webServer) APIUpdateWord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Word   *string `json:"word"`
		Hidden *bool   `json:"hidden"`
	}
	if err := readJSON(r, &body); err != nil {
		writeAPIError(w, err)
		return
	}
	word, err := e.admin.UpdateWord(r.Context(), r.PathValue("id"), usecase.WordChange{Word: body.Word, Hidden: body.Hidden})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIWords([]model.Word{word})[0])
}

func (e *webServer) APIRemoveWord(w http.ResponseWriter, r *http.Request) {
	hidden := true
	if _, err := e.admin.UpdateWord(r.Context(), r.PathValue("id"), usecase.WordChange{Hidden: &hidden}); err != nil {
		writeAPIError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func client(r *http.Request) string {
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := addr.Addr().Unmap()
	if forwarded := r.Header.Values("X-Forwarded-For"); ip.IsLoopback() && len(forwarded) > 0 {
		hops := strings.Split(forwarded[len(forwarded)-1], ",")
		if proxied, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
			ip = proxied.Unmap()
		}
	}
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	return ip.String()
}
