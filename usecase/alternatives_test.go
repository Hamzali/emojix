package usecase_test

import (
	"context"
	"errors"
	"testing"

	"emojix/usecase"
)

func TestAlternatives_AreTheAnswerToo(t *testing.T) {
	ctx := context.Background()
	tb := newTable(t, "Firefighter")
	if _, err := tb.db.Exec("UPDATE words SET alternatives = 'Fireman|Fire brigade officer'"); err != nil {
		t.Fatal(err)
	}
	tb.pick(t)
	stored := tb.count(t, "messages")

	for guess, want := range map[string]usecase.GuessResult{
		"firemen":              usecase.GuessClose, // a typo of the other name
		"is it a fireman?":     usecase.GuessWordy,
		"fire brigade oficcer": usecase.GuessClose,
		// Mentioned among too much else: kept back, and not told.
		"the fireman went up a very long ladder today": usecase.GuessAsChat,
	} {
		if got, err := tb.guess("bob", guess); got != want || err != nil {
			t.Errorf("guess %q = %v, %v, want %v", guess, got, err, want)
		}
	}
	for _, line := range []string{"maybe a fireman", "FIRE-MAN!", "some firemann maybe"} {
		if err := tb.uc.Message(ctx, tb.gameID, "bob", line); err != nil {
			t.Errorf("chat %q: %v", line, err)
		}
	}
	if n := tb.count(t, "messages"); n != stored {
		t.Errorf("%d lines stored, want none", n-stored)
	}

	// As many words as the longest name has make a guess, not chat.
	if got, err := tb.guess("bob", "one two three"); got != usecase.GuessWrong || err != nil {
		t.Errorf("three words = %v, %v, want GuessWrong", got, err)
	}

	if got, err := tb.guess("bob", "FIREMAN"); got != usecase.GuessCorrect || err != nil {
		t.Fatalf("other name = %v, %v, want GuessCorrect", got, err)
	}
	state, err := tb.uc.GameState(ctx, tb.gameID, "bob")
	if err != nil || state.Word != "Firefighter" {
		t.Errorf("the board shows %q, %v", state.Word, err)
	}
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "a fireman!"); !errors.Is(err, usecase.ErrSpoiler) {
		t.Errorf("chat by a solver: %v, want ErrSpoiler", err)
	}
}
