package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type Reaction struct{ Emoji, Label string }

var Reactions = []Reaction{
	{"😂", "Funny"},
	{"❤️", "Love it"},
	{"👏", "Well told"},
	{"🤯", "Mind blown"},
	{"🥳", "Party"},
}

const (
	reactionBurst    = 5
	reactionInterval = time.Second
)

var ErrGuessFirst = errors.New("only those who know the word can react")

type ReactionNotification struct {
	Emoji   string
	Avatar  string
	onlyFor []string
}

func (n *ReactionNotification) GetType() string { return "reaction" }
func (n *ReactionNotification) GetData() string {
	data, _ := json.Marshal(n)
	return string(data)
}
func (n *ReactionNotification) ParseData(data string) error { return json.Unmarshal([]byte(data), n) }

func (e *emojixUsecase) React(ctx context.Context, gameID, userID, turnID, emoji string) error {
	ctx = context.WithoutCancel(ctx)
	if !slices.ContainsFunc(Reactions, func(r Reaction) bool { return r.Emoji == emoji }) {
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
