package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"emojix/repository"
)

// oracle reads the database of the server: what really happened, to compare
// with what players see, and the answers.
type oracle struct {
	mu      sync.Mutex
	db      *sql.DB
	version int64 // changes whenever the server commits something
	cache   map[string]*truth
}

type player struct {
	id, name string
	active   bool
	missed   int
}

type turn struct {
	id, teller, wordID, word string
	names                    []string // of the word: every right answer
	options, optionIDs       []string // the words on offer
	hints                    []string
	created, started, ended  time.Time

	hinted    time.Time // first emoji
	endReason string    // "idle", "skipped" or empty
}

type message struct {
	id, turn, player, text string
	created                time.Time
}

type reaction struct{ turn, player string }

type score struct {
	message, turn, player string
	points                int
	created               time.Time
}

// truth is a game as stored at one moment. It is never changed.
type truth struct {
	rounds     int
	finished   time.Time
	next       string
	players    []player // in the order they joined
	turns      []turn
	messages   []message
	reactions  []reaction
	scores     []score
	words      []string        // IDs of what can be played
	played     map[string]bool // IDs of the words of the games this one is a rematch of
	boardState string          // equal for equal players and scores
}

func openOracle(file string) (*oracle, error) {
	db, err := repository.OpenReadOnly(file)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // data_version only means something within one connection
	return &oracle{db: db, cache: map[string]*truth{}}, nil
}

var errNoSuchGame = errors.New("the game is not in this database: is -db the file the server uses?")

// game returns the stored state, at least as new as the moment of the call.
func (o *oracle) game(id string) (*truth, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var version int64
	if err := o.db.QueryRow(`PRAGMA data_version`).Scan(&version); err != nil {
		return nil, fmt.Errorf("read the database: %w", err)
	}
	if version != o.version {
		o.version = version
		clear(o.cache)
	}
	if t := o.cache[id]; t != nil {
		return t, nil
	}
	t, err := o.read(id)
	if err != nil {
		return nil, fmt.Errorf("read the database: %w", err)
	}
	o.cache[id] = t
	return t, nil
}

// stillPlayed is how long a game counts as being played after the last thing
// that happened in it.
const stillPlayed = 10 * time.Minute

// othersPlay reports whether people are in a game on this server. Games with
// nobody but bots are left over from earlier runs.
func (o *oracle) othersPlay() (bool, error) {
	var found bool
	err := o.db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM games g
			WHERE g.finished_at IS NULL
			AND MAX(g.created_at,
				COALESCE(g.started_at, 0),
				COALESCE((SELECT MAX(joined_at) FROM players WHERE game_id = g.id), 0),
				COALESCE((SELECT MAX(created_at) FROM messages WHERE game_id = g.id), 0),
				COALESCE((SELECT MAX(MAX(created_at, COALESCE(started_at, 0), COALESCE(hinted_at, 0), COALESCE(ended_at, 0))) FROM game_turns WHERE game_id = g.id), 0)
			) > ?
			AND EXISTS (
				SELECT 1 FROM players p JOIN users u ON u.id = p.player_id
				WHERE p.game_id = g.id AND u.nickname NOT GLOB ?
			)
		)`, time.Now().Add(-stillPlayed).UnixMicro(), botNames).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read the database: %w", err)
	}
	return found, nil
}

func (o *oracle) hasUser(id string) (found bool, err error) {
	err = o.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)`, id).Scan(&found)
	return found, err
}

func (o *oracle) read(id string) (*truth, error) {
	tx, err := o.db.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := &truth{played: map[string]bool{}}
	var listID string
	var finished sql.NullInt64
	err = tx.QueryRow(`SELECT list_id, rounds, finished_at, COALESCE(next_game_id, '') FROM games WHERE id = ?`, id).
		Scan(&listID, &t.rounds, &finished, &t.next)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoSuchGame
	}
	if err != nil {
		return nil, err
	}
	t.finished = storedTime(finished)

	each := func(query string, scan func(*sql.Rows) error, args ...any) {
		if err != nil {
			return
		}
		var rows *sql.Rows
		if rows, err = tx.Query(query, args...); err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			if err = scan(rows); err != nil {
				return
			}
		}
		err = rows.Err()
	}
	each(`SELECT u.id, u.nickname, p.state = 'active', p.rounds_missed FROM players p JOIN users u ON u.id = p.player_id
		WHERE p.game_id = ? ORDER BY p.joined_at, p.rowid`, func(rows *sql.Rows) error {
		var p player
		defer func() { t.players = append(t.players, p) }()
		return rows.Scan(&p.id, &p.name, &p.active, &p.missed)
	}, id)
	each(`SELECT t.id, t.teller_id, COALESCE(t.word_id, ''), COALESCE(w.word, ''), COALESCE(w.alternatives, ''), a.word, b.word, c.word,
		t.option_a, t.option_b, t.option_c, t.emoji_hint, t.created_at, t.started_at, t.ended_at, t.hinted_at, t.end_reason
		FROM game_turns t LEFT JOIN words w ON w.id = t.word_id
		JOIN words a ON a.id = t.option_a JOIN words b ON b.id = t.option_b JOIN words c ON c.id = t.option_c
		WHERE t.game_id = ? ORDER BY t.created_at, t.rowid`, func(rows *sql.Rows) error {
		u := turn{options: make([]string, 3), optionIDs: make([]string, 3)}
		var hints, alternatives string
		var created, started, ended, hinted sql.NullInt64
		err := rows.Scan(&u.id, &u.teller, &u.wordID, &u.word, &alternatives, &u.options[0], &u.options[1], &u.options[2],
			&u.optionIDs[0], &u.optionIDs[1], &u.optionIDs[2], &hints, &created, &started, &ended, &hinted, &u.endReason)
		u.names = append([]string{u.word}, strings.FieldsFunc(alternatives, func(r rune) bool { return r == '|' })...)
		u.hinted = storedTime(hinted)
		u.hints = strings.Fields(hints)
		u.created, u.started, u.ended = storedTime(created), storedTime(started), storedTime(ended)
		t.turns = append(t.turns, u)
		return err
	}, id)
	each(`SELECT id, COALESCE(turn_id, ''), player_id, content, created_at FROM messages WHERE game_id = ? ORDER BY created_at, rowid`, func(rows *sql.Rows) error {
		var m message
		var created sql.NullInt64
		err := rows.Scan(&m.id, &m.turn, &m.player, &m.text, &created)
		m.created = storedTime(created)
		t.messages = append(t.messages, m)
		return err
	}, id)
	each(`SELECT turn_id, player_id FROM reactions WHERE turn_id IN (SELECT id FROM game_turns WHERE game_id = ?)`, func(rows *sql.Rows) error {
		var re reaction
		err := rows.Scan(&re.turn, &re.player)
		t.reactions = append(t.reactions, re)
		return err
	}, id)
	each(`SELECT message_id, turn_id, player_id, score, created_at FROM game_scores WHERE game_id = ? ORDER BY created_at, rowid`, func(rows *sql.Rows) error {
		var s score
		var created sql.NullInt64
		err := rows.Scan(&s.message, &s.turn, &s.player, &s.points, &created)
		s.created = storedTime(created)
		t.scores = append(t.scores, s)
		return err
	}, id)
	each(`SELECT id FROM words WHERE retired = 0 AND list_id IN (SELECT id FROM word_lists WHERE id = ? OR mix_id = ?)`, func(rows *sql.Rows) error {
		var word string
		err := rows.Scan(&word)
		t.words = append(t.words, word)
		return err
	}, listID, listID)
	each(`WITH RECURSIVE earlier(id) AS (
			SELECT id FROM games WHERE next_game_id = ? UNION SELECT g.id FROM games g JOIN earlier ON g.next_game_id = earlier.id
		) SELECT word_id FROM game_turns WHERE word_id IS NOT NULL AND game_id IN (SELECT id FROM earlier)`, func(rows *sql.Rows) error {
		var word string
		err := rows.Scan(&word)
		t.played[word] = true
		return err
	}, id)
	t.boardState = fmt.Sprint(t.players, len(t.scores))
	return t, err
}

func storedTime(us sql.NullInt64) time.Time {
	if !us.Valid {
		return time.Time{}
	}
	return time.UnixMicro(us.Int64)
}

// latest is the current turn, or an empty one.
func (t *truth) latest() turn {
	if len(t.turns) == 0 {
		return turn{}
	}
	return t.turns[len(t.turns)-1]
}

func (t *truth) player(id string) (player, bool) {
	i := slices.IndexFunc(t.players, func(p player) bool { return p.id == id })
	if i < 0 {
		return player{}, false
	}
	return t.players[i], true
}

func (t *truth) active() int {
	n := 0
	for _, p := range t.players {
		if p.active {
			n++
		}
	}
	return n
}

func (t *truth) solved(turnID, playerID string) bool {
	return slices.ContainsFunc(t.scores, func(s score) bool { return s.turn == turnID && s.player == playerID })
}

// ranking is the order and the points everyone should see, with the places only
// a finished game has.
func (t *truth) ranking(withGone bool) []place {
	points := map[string]int{}
	for _, s := range t.scores {
		points[s.player] += s.points
	}
	places := []place{}
	for _, p := range t.players {
		if p.active || withGone {
			places = append(places, place{name: p.name, score: points[p.id]})
		}
	}
	slices.SortStableFunc(places, func(a, b place) int { return b.score - a.score })
	for i := range places {
		places[i].rank = fmt.Sprint(i + 1)
		if i > 0 && places[i].score == places[i-1].score {
			places[i].rank = places[i-1].rank
		}
	}
	for i := range places {
		if places[i].rank == "1" && places[i].score > 0 {
			places[i].rank = "🏆"
		}
	}
	return places
}
