package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// RoundChoice is an option of the rounds select in the lobby.
type RoundChoice struct {
	Count   int
	Default bool
}

func roundChoices() []RoundChoice {
	choices := []RoundChoice{}
	for _, n := range usecase.RoundOptions {
		choices = append(choices, RoundChoice{Count: n, Default: n == usecase.DefaultRounds})
	}
	return choices
}

// parseRounds reads the posted rounds; leaving them out means the default.
// Which numbers are allowed is up to InitGame.
func parseRounds(s string) (int, error) {
	if s == "" {
		return usecase.DefaultRounds, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, usecase.ErrInvalidRounds
	}
	return n, nil
}

// headline announces the winner of a finished game, or everyone who tied.
func headline(standings []model.Standing) string {
	var winners []string
	for _, s := range standings {
		if s.Winner {
			winners = append(winners, strings.TrimSpace(s.Avatar+" "+s.Nickname))
		}
	}
	const shown = 3
	switch n := len(winners); {
	case n == 0:
		return "Nobody scored"
	case n == 1:
		return winners[0] + " wins!"
	case n > shown+1:
		return fmt.Sprintf("%s and %d more tie!", strings.Join(winners[:shown], ", "), n-shown)
	default:
		return strings.Join(winners[:n-1], ", ") + " and " + winners[n-1] + " tie!"
	}
}

func (e *webServer) PlayAgain(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	nextGameID, err := e.emojixUsecase.PlayAgain(r.Context(), r.PathValue("id"), session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to play again")
		return
	}
	http.Redirect(w, r, "/game/"+nextGameID, http.StatusSeeOther)
}
