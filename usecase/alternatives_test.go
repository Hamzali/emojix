package usecase_test

import (
	"context"
	"errors"
	"testing"

	"emojix/usecase"
)

func TestAlternatives_AreTheAnswerToo(t *testing.T) {
	ctx := context.Background()
	tb := newTable(t, "Santa Claus")
	if _, err := tb.db.Exec("UPDATE words SET alternatives = 'Father Christmas|Old Saint Nicholas'"); err != nil {
		t.Fatal(err)
	}
	tb.pick(t)
	stored := tb.count(t, "messages")

	// Held back, without telling the guesser why.
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "maybe father christmas?"); err != nil {
		t.Errorf("chat: %v", err)
	}
	if n := tb.count(t, "messages"); n != stored {
		t.Errorf("%d lines stored, want none", n-stored)
	}

	// As long as the longest name is no reason to refuse a guess.
	if _, err := tb.guess("bob", "one two three"); err != nil {
		t.Errorf("three words: %v", err)
	}
	var tooMany usecase.TooManyWordsError
	if _, err := tb.guess("bob", "one two three four"); !errors.As(err, &tooMany) || tooMany.Want != 2 {
		t.Errorf("four words: %v, want the length of the word on the board", err)
	}

	if correct, err := tb.guess("bob", "FATHER Christmas"); !correct || err != nil {
		t.Fatalf("other name: %v %v", correct, err)
	}
	state, err := tb.uc.GameState(ctx, tb.gameID, "bob")
	if err != nil || state.Word != "Santa Claus" {
		t.Errorf("the board shows %q, %v", state.Word, err)
	}
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "father christmas!"); !errors.Is(err, usecase.ErrSpoiler) {
		t.Errorf("chat by a solver: %v, want ErrSpoiler", err)
	}
}
