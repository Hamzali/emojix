package usecase_test

import (
	"emojix/usecase"
	"testing"
)

func TestGameMsgNotification_ContentSurvives(t *testing.T) {
	for _, content := range []string{"hello, world", "a,b,c,d", "forged,1", "two\r\nlines", `"quoted" <b>`, "🍎,🍌"} {
		n := &usecase.GameMsgNotification{ID: "m", UserID: "u", Nickname: "Nick,name", Content: content}
		assertMsg(t, n, *n)
	}
}
