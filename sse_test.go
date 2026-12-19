package emojix

import (
	"bytes"
	"context"
	"emojix/model"
	"emojix/usecase"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
)

// The seat can be released right after the stream was accepted.
func TestSse_UnseatedPlayerIsToldToReload(t *testing.T) {
	uc := newMockUsecase()
	uc.GameStateFn = func(context.Context, string, string) (model.GameState, error) {
		return model.GameState{}, usecase.ErrUserNotInGame
	}
	uc.GameUpdatesFn = func(_ context.Context, _, _ string, send usecase.GameUpdateHandler) error {
		return send(usecase.SyncEvent, "")
	}
	w := httptest.NewRecorder()
	newServer(uc, &MockView{}).Sse(w, setGameID(withSession(newReq("GET", "/game/g1/sse?v=x", nil), "u1", "nick"), "g1"))
	if !strings.Contains(w.Body.String(), "event: resync\n") {
		t.Errorf("body = %q, want a resync", w.Body.String())
	}
}

func TestSse_RefusalCannotForgeLogLines(t *testing.T) {
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	uc := newMockUsecase()
	uc.CheckPlayerFn = func(context.Context, string, string) error { return usecase.ErrUserNotInGame }
	newServer(uc, &MockView{}).Sse(httptest.NewRecorder(), setGameID(withSession(newReq("GET", "/game/g1/sse", nil), "u1", "nick"), "x\nFORGED"))
	if strings.Contains(out.String(), "\nFORGED") {
		t.Errorf("log = %q", out.String())
	}
}
