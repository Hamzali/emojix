package model

import "time"

type Game struct {
	ID     string
	ListID string
	Rounds int
	Pace   string

	StartedAt  time.Time
	FinishedAt time.Time
	NextGameID string

	CreatedAt time.Time
	UpdatedAt time.Time
}

type WordList struct {
	ID     string
	Title  string
	Hidden bool
	MixID  string
	Words  int
}

type Word struct {
	ID     string
	ListID string
	Word   string
	Hidden bool

	Alternatives []string
}

func (w Word) Answers() []string {
	return append([]string{w.Word}, w.Alternatives...)
}

type GameTurn struct {
	ID        string
	GameID    string
	Pace      string
	WordID    string
	TellerID  string
	OptionA   string
	OptionB   string
	OptionC   string
	EmojiHint string
	CreatedAt time.Time
	StartedAt time.Time
	EndedAt   time.Time

	HintedAt   time.Time
	EndReason  string
	AutoPicked bool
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

const (
	ActivePlayerState   PlayerState = "active"
	InactivePlayerState PlayerState = "inactive"
)

type Player struct {
	ID       string
	Nickname string
	Avatar   string

	State string

	RoundsMissed int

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
	TurnPoints  int
}

type Standing struct {
	LeaderboardEntry
	Rank   int
	Winner bool
}

type TurnRecap struct {
	TurnID       string
	Word         string
	Hints        []string
	Teller       Player
	TellerPoints int
	Solvers      []Solver
	Loved        int
}

type Solver struct {
	Player
	Me     bool
	Took   time.Duration
	Points int
	Extra  int
}

type Award struct {
	Icon    string
	Title   string
	Winners []Player
	Detail  string
}

type PlayedTurn struct {
	GameTurn
	Word string
}

type GameStateMessage struct {
	ID       string
	Me       bool
	Content  string
	Nickname string
	Avatar   string
	IsSystem bool
	IsGuess  bool
	IsClose  bool
}

type GameState struct {
	GameID            string
	CurrentUserID     string
	TurnID            string
	TurnStartedAt     time.Time
	TurnDuration      time.Duration
	TurnEnded         bool
	AwaitingPick      bool
	WaitingRoom       bool
	CanStart          bool
	WaitingForPlayers bool
	LeftPlayers       []string
	EndReason         string
	IsTeller          bool
	TellerNickname    string
	TellerAvatar      string
	AutoPicked        bool
	CanSkip           bool
	IdleWarnAt        time.Time
	IdleAt            time.Time
	WordOptions       []Word
	Word              string
	Hints             []string
	LetterCount       int
	WordCount         int
	Messages          []GameStateMessage
	Leaderboard       []LeaderboardEntry

	Round    int
	Rounds   int
	Pace     string
	LastTurn bool

	Recap      TurnRecap
	NextTeller Player

	Finished   bool
	Standings  []Standing
	Spectator  bool
	NextGameID string
	Gallery    []TurnRecap
	Awards     []Award
}
