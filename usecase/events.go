package usecase

type Signal string

func (s Signal) EventName() string { return string(s) }

const (
	Sync           Signal = "sync"
	Hinted         Signal = "hint"
	ProfileChanged Signal = "profile"
	GameOver       Signal = "gameover"
	PlayingAgain   Signal = "playagain"
	LettersShown   Signal = "letters"
	Joined         Signal = "join"
	WordPicked     Signal = "wordpicked"
	NewTurn        Signal = "newturn"
	Guessed        Signal = "guessed"
	TurnEnded      Signal = "turnended"
	Paused         Signal = "paused"
	Resync         Signal = "resync"
	Left           Signal = "left"
)
