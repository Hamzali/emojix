package model

import "time"

type Game struct {
	ID     string
	ListID string
	Rounds int    // how many times everyone gets to tell
	Pace   string // see usecase.Paces

	StartedAt  time.Time // zero while players gather in the waiting room
	FinishedAt time.Time // zero while the game is on
	NextGameID string    // rematch, set once someone presses "Play again"

	CreatedAt time.Time
	UpdatedAt time.Time
}

type WordList struct {
	ID    string
	Title string
}

type Word struct {
	ID     string
	ListID string
	Word   string
	Hint   string

	Alternatives []string // other names that are right answers too
}

// Answers returns everything that names the word, the word itself first.
func (w Word) Answers() []string {
	return append([]string{w.Word}, w.Alternatives...)
}

type GameTurn struct {
	ID        string
	GameID    string
	Pace      string // that of the game
	WordID    string // empty until teller picks
	TellerID  string
	OptionA   string
	OptionB   string
	OptionC   string
	EmojiHint string // live emoji board; each emoji is followed by a space
	CreatedAt time.Time
	StartedAt time.Time // zero until teller picks
	EndedAt   time.Time // set only when the turn was cut short: all guessed, players left, or EndReason

	HintedAt   time.Time // when the first emoji came, also if the board was cleared since
	EndReason  string    // usecase.EndedIdle, EndedSkipped or empty
	AutoPicked bool      // the teller did not choose the word themselves
}

type Score struct {
	GameID    string
	PlayerID  string
	MessageID string
	TurnID    string
	Score     int
	CreatedAt time.Time
}

type PlayerState = string

var ActivePlayerState PlayerState = "active"
var InactivePlayerState PlayerState = "inactive"

type Player struct {
	ID       string
	Nickname string
	Avatar   string

	State string

	RoundsMissed int // rounds over before they sat down, counted as told

	JoinedAt time.Time
}

type Message struct {
	ID        string
	Content   string
	PlayerID  string
	TurnID    string
	CreatedAt time.Time
}

type User struct {
	ID       string
	Nickname string
	Avatar   string

	CreatedAt time.Time
	UpdatedAt time.Time
}

type LeaderboardEntry struct {
	PlayerID    string
	Nickname    string
	Avatar      string
	Me          bool
	GuessedWord bool
	IsTeller    bool
	Score       int
	TurnPoints  int // part of Score gained in the latest turn
}

// Standing is a line of the final ranking. Equal scores share a rank.
type Standing struct {
	LeaderboardEntry
	Rank   int
	Winner bool
}

// TurnRecap tells how a turn went. It holds the answer.
type TurnRecap struct {
	Word         string // empty if none was picked
	Hints        []string
	Teller       Player
	TellerPoints int
	Solvers      []Solver // fastest first
	Loved        int      // how many players reacted, only when Finished
}

// Solver is a player who guessed the word of a turn.
type Solver struct {
	Player
	Me      bool
	Took    time.Duration
	Seconds int // the same for people, at least 1
	Points  int
	Extra   int // on top of Points, for the first right guess
}

// Award is a friendly mention on the final screen. Those who tie share it.
type Award struct {
	Icon    string
	Title   string
	Winners []Player
	Detail  string
}

// PlayedTurn is a turn together with the word that was told.
type PlayedTurn struct {
	GameTurn
	Word string
}

type GameStateMessage struct {
	ID       string // empty if unknown
	Me       bool
	Content  string
	Nickname string
	Avatar   string
	IsSystem bool // correct-guess announcement, not a chat line
	IsGuess  bool // wrong-guess line (live response; optional style)
	IsClose  bool // near miss; only its author and the teller get the line
}

type GameState struct {
	GameID            string
	CurrentUserID     string
	TurnID            string
	TurnStartedAt     time.Time
	TurnDuration      time.Duration // length of the running countdown (pick or guess phase)
	TurnEnded         bool
	AwaitingPick      bool
	WaitingRoom       bool     // nobody pressed Start yet
	CanStart          bool     // enough players are in the waiting room
	WaitingForPlayers bool     // a started game has too few players to go on
	LeftPlayers       []string // names of those who left, only while waiting
	EndReason         string   // why the turn was cut short; see GameTurn
	IsTeller          bool
	TellerNickname    string
	TellerAvatar      string
	AutoPicked        bool      // teller-only: the word was picked for them
	CanSkip           bool      // teller-only, while playing
	IdleWarnAt        time.Time // teller-only, until the first emoji or right guess: when to warn them
	IdleAt            time.Time // and when the turn ends without one
	WordOptions       []Word    // teller-only, while AwaitingPick
	Word              string
	Hints             []string // emoji the teller has sent this turn, in order
	LetterCount       int      // letters in the secret word (spaces excluded)
	WordCount         int      // whitespace-separated words in the secret
	Messages          []GameStateMessage
	Leaderboard       []LeaderboardEntry

	Round    int    // round being played, 0 before the first turn
	Rounds   int    // rounds in the whole game
	Pace     string // only in the waiting room
	LastTurn bool   // nobody is left to tell after this turn

	Recap      TurnRecap // only when TurnEnded
	NextTeller Player    // only when TurnEnded and another turn follows

	Finished   bool
	Standings  []Standing // final ranking, only when Finished
	Spectator  bool       // looks at a finished game they never played in
	NextGameID string
	Gallery    []TurnRecap // every word of the game, only when Finished
	Awards     []Award
}
