package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Reactions are all cheerful, so each of them says that the story was liked.
var Reactions = []struct{ Emoji, Label string }{
	{"😂", "Funny"},
	{"❤️", "Love it"},
	{"👏", "Well told"},
	{"🤯", "Mind blown"},
	{"🥳", "Party"},
}

// A player may send a few at once, then one per interval.
const (
	reactionBurst    = 5
	reactionInterval = time.Second
)

// ErrGuessFirst is returned to players who react to a story they don't know yet.
var ErrGuessFirst = errors.New("only those who know the word can react")

// ReactionNotification is a reaction to show for a moment.
type ReactionNotification struct {
	Emoji   string
	Avatar  string   // of the sender
	onlyFor []string // the only players who get it; nil: everyone
}

func (n *ReactionNotification) GetType() string { return "reaction" }
func (n *ReactionNotification) GetData() string {
	data, _ := json.Marshal(n) // plain strings cannot fail
	return string(data)
}
func (n *ReactionNotification) ParseData(data string) error { return json.Unmarshal([]byte(data), n) }

// React shows a reaction to the story of a turn. During the turn only those who
// know the word can react, and only they see it: a laugh right after a guess
// would be a hint to the others. Once the turn is over it is for everyone, until
// the next teller has picked a word. The first one of each player counts for the award; the teller's own do not.
func (e *emojixUsecase) React(ctx context.Context, gameID, userID, turnID, emoji string) error {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	known := false
	for _, r := range Reactions {
		known = known || r.Emoji == emoji
	}
	if !known {
		return ErrNotEmoji
	}
	latest, err := e.playerTurn(ctx, gameID, userID)
	if err != nil {
		return err
	}
	turn := latest
	if turn.WordID == "" && turn.EndedAt.IsZero() {
		story, ok, err := e.storyBefore(ctx, turn)
		if err != nil || !ok {
			return err
		}
		turn = story.GameTurn
	}
	// A tap that came late, or there was no story.
	if turn.ID != turnID || turn.WordID == "" || turn.EndReason != "" || e.isFinished(ctx, gameID) {
		return nil
	}

	notif := &ReactionNotification{Emoji: emoji}
	if turn.ID == latest.ID && !e.turnOver(turn) {
		if userID == turn.TellerID {
			return ErrTellerNoChat
		}
		scores, err := e.gameRepo.GetScores(ctx, gameID)
		if err != nil {
			return err
		}
		if !solvedTurn(scores, turn.ID, userID) {
			return ErrGuessFirst
		}
		notif.onlyFor = []string{turn.TellerID}
		for _, s := range scores {
			if s.TurnID == turn.ID {
				notif.onlyFor = append(notif.onlyFor, s.PlayerID)
			}
		}
	}
	if err := e.reactionLimiter.allow(userID, e.clock.Now()); err != nil {
		return err
	}
	if userID != turn.TellerID {
		if err := e.gameRepo.AddReaction(ctx, turn.ID, userID); err != nil {
			return err
		}
	}
	player, err := e.GamePlayer(ctx, gameID, userID)
	if err != nil {
		return err
	}
	notif.Avatar = player.Avatar
	e.gameNotifier.PubAll(gameID, notif)
	return nil
}

func (n *ReactionNotification) isFor(userID string) bool {
	return n.onlyFor == nil || slices.Contains(n.onlyFor, userID)
}
