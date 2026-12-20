package usecase

import "time"

const (
	guessBasePoints  = 5
	guessSpeedPoints = 10
	firstGuessPoints = 3
	tellerPoints     = 5
)

func guessPoints(left, turn time.Duration) int {
	if left <= 0 || turn <= 0 {
		return guessBasePoints
	}
	left = min(left, turn)
	return guessBasePoints + int((guessSpeedPoints*left+turn-1)/turn)
}
