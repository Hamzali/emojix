package usecase

import "time"

const (
	guessBasePoints  = 5
	guessSpeedPoints = 10
	firstGuessPoints = 3 // on top, for the first correct guess of a turn
	tellerPoints     = 5 // per correct guess
)

// guessPoints scores a correct guess: a fixed part plus up to guessSpeedPoints
// in proportion to the time left, rounded up.
func guessPoints(left, turn time.Duration) int {
	if left <= 0 || turn <= 0 {
		return guessBasePoints
	}
	left = min(left, turn)
	return guessBasePoints + int((guessSpeedPoints*left+turn-1)/turn)
}
