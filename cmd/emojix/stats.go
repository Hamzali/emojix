package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"emojix/repository"
)

const abandonedAfter = 10 * time.Minute

func stats(ctx context.Context, out io.Writer, args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	dbName := fs.String("db", "emojix.db", "sqlite file")
	turns := fs.Bool("turns", false, "also list every turn")
	names := fs.Bool("names", false, "show nicknames, and the words players typed for their own games")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	db, err := repository.OpenReadOnly(*dbName)
	if err != nil {
		return err
	}
	defer db.Close()
	games, err := loadGames(ctx, db, *names)
	if err != nil {
		return fmt.Errorf("read %s (is it up to date? see `emojix migrate up`): %w", *dbName, err)
	}

	now := time.Now()
	var total tally
	for _, g := range games {
		var t tally
		g.addTo(&t, now)
		g.addTo(&total, now)
		fmt.Fprintf(out, "Game %.8s  %s  %s\n", g.id, g.created.Format("2006-01-02 15:04"), g.state(now))
		t.print(out)
		if *turns {
			g.printTurns(out, now, *names)
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "All %d games\n", len(games))
	total.print(out)
	fmt.Fprintln(out, "\nNot stored, so not shown: whether a line was a wrong guess or chat, and near misses.")
	if len(games) > 0 && !games[0].idleKnown {
		fmt.Fprintln(out, "This database is from before skipped turns, so it does not tell when the first emoji came\nand whether a word was picked for the teller.")
	}
	return nil
}

type statPlayer struct {
	name string
	left bool
}

type statTurn struct {
	id, teller, word, board string
	created                 time.Time
	picked                  time.Time
	ended                   time.Time
	firstEmoji              time.Time
	endReason               string
	autoPicked              bool
	right                   []time.Duration
	maybeGuesses            int
	chat                    int
}

func (t *statTurn) wasTold() bool {
	return t.endReason == "" && (!t.firstEmoji.IsZero() || strings.TrimSpace(t.board) != "")
}

type statGame struct {
	id                string
	created, finished time.Time
	lastSeen          time.Time
	rounds            int
	idleKnown         bool
	players           map[string]statPlayer
	order             []string
	turns             []*statTurn
}

func (g *statGame) state(now time.Time) string {
	switch {
	case !g.finished.IsZero():
		return "finished"
	case !g.abandoned(now):
		return "running"
	case len(g.turns) == 0:
		return "abandoned before it started"
	default:
		return "abandoned"
	}
}

func (g *statGame) abandoned(now time.Time) bool {
	return g.finished.IsZero() && now.Sub(g.lastSeen) > abandonedAfter
}

func (g *statGame) whyNotPicked(i int, now time.Time) (why string, stuck bool) {
	last := i == len(g.turns)-1 && g.finished.IsZero()
	switch {
	case g.turns[i].endReason == "skipped":
		return "teller skipped", true
	case last && !g.abandoned(now):
		return "waiting for a pick", false
	case g.players[g.turns[i].teller].left:
		return "teller left", true
	case last:
		return "game stopped while waiting for the pick", true
	default:
		return "pick time ran out", true
	}
}

type tally struct {
	games, abandoned, players, left, rounds, turns int
	waiting, picked, noEmoji, solved, right        int
	open                                           int
	maybeGuesses, chat                             int
	unpicked                                       []string
	idleKnown                                      bool
	autoPicked, idle, skipped                      int
	toStart, toPick, toEmoji, toGuess              []time.Duration
	nobodyGot                                      []string
}

func (g *statGame) addTo(t *tally, now time.Time) {
	t.games++
	t.players += len(g.players)
	t.rounds += g.rounds
	t.turns += len(g.turns)
	t.idleKnown = t.idleKnown || g.idleKnown
	if g.abandoned(now) {
		t.abandoned++
	}
	for _, p := range g.players {
		if p.left {
			t.left++
		}
	}
	if len(g.turns) > 0 {
		t.toStart = append(t.toStart, g.turns[0].created.Sub(g.created))
	}
	for i, turn := range g.turns {
		t.maybeGuesses += turn.maybeGuesses
		t.chat += turn.chat
		if turn.picked.IsZero() {
			if why, stuck := g.whyNotPicked(i, now); stuck {
				t.unpicked = append(t.unpicked, why)
			} else {
				t.waiting++
			}
			continue
		}
		t.picked++
		if turn.autoPicked {
			t.autoPicked++
		} else {
			t.toPick = append(t.toPick, turn.picked.Sub(turn.created))
		}
		switch turn.endReason {
		case "idle":
			t.idle++
		case "skipped":
			t.skipped++
		}
		if !turn.firstEmoji.IsZero() {
			t.toEmoji = append(t.toEmoji, turn.firstEmoji.Sub(turn.picked))
		} else if strings.TrimSpace(turn.board) == "" {
			t.noEmoji++
		}
		t.right += len(turn.right)
		t.toGuess = append(t.toGuess, turn.right...)
		running := i == len(g.turns)-1 && turn.ended.IsZero() && g.finished.IsZero() && !g.abandoned(now)
		switch {
		case len(turn.right) > 0:
			t.solved++
		case running:
			t.open++
		case turn.wasTold():
			t.nobodyGot = append(t.nobodyGot, turn.word)
		}
	}
}

func (t *tally) print(out io.Writer) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	defer tw.Flush()
	line := func(label, format string, args ...any) {
		fmt.Fprintf(tw, "  %s\t%s\n", label, fmt.Sprintf(format, args...))
	}
	perPicked := func(n int) float64 { return float64(n) / float64(max(1, t.picked)) }

	players := fmt.Sprint(t.players)
	if t.left > 0 {
		players += fmt.Sprintf(" (%d left)", t.left)
	}
	line("players", "%s", players)
	line("rounds", "%d", t.rounds)
	line("turns", "%d", t.turns)
	if t.games != 1 {
		line("abandoned", "%d of %d", t.abandoned, t.games)
	}
	if t.turns == 0 {
		return
	}
	line("time to the first turn", "%s", spread(t.toStart))
	if len(t.unpicked) == 0 {
		line("never picked", "0")
	} else {
		line("never picked", "%d (%s): %s", len(t.unpicked), percent(len(t.unpicked), t.turns), strings.Join(countEach(t.unpicked, "%d %s"), ", "))
	}
	if t.waiting > 0 {
		line("waiting for a pick", "%d", t.waiting)
	}
	if t.picked > 0 {
		line("time to pick", "%s", spread(t.toPick))
		if t.idleKnown {
			line("picked for the teller", "%d of %d", t.autoPicked, t.picked)
			line("time to the first emoji", "%s", spread(t.toEmoji))
			line("no emoji at all", "%d of %d picked turns", t.noEmoji, t.picked)
			line("cut short", "%d without an emoji in time, %d skipped after the pick", t.idle, t.skipped)
		} else {
			line("no emoji on the board", "%d of %d picked turns", t.noEmoji, t.picked)
		}
		solved := fmt.Sprintf("%d of %d picked turns (%s)", t.solved, t.picked, percent(t.solved, t.picked))
		if t.open > 0 {
			solved += fmt.Sprintf(", %d still running", t.open)
		}
		line("solved", "%s", solved)
		line("time to a right guess", "%s", spread(t.toGuess))
		line("right guesses", "%d (%.1f per picked turn)", t.right, perPicked(t.right))
		line("guesses or chat", "%d (%.1f per picked turn)", t.maybeGuesses, perPicked(t.maybeGuesses))
	}
	line("chat lines", "%d", t.chat)
	if len(t.nobodyGot) > 0 {
		words := countEach(t.nobodyGot, "%[2]s ×%[1]d")
		for i := range words {
			words[i] = strings.TrimSuffix(words[i], " ×1")
		}
		line("nobody got", "%s", strings.Join(words, ", "))
	}
}

func (g *statGame) printTurns(out io.Writer, now time.Time, names bool) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	defer tw.Flush()
	fmt.Fprintln(tw, "  turn\tteller\tpick\tword and board\tright guesses\tother lines")
	for i, t := range g.turns {
		teller := fmt.Sprintf("player %d", slices.Index(g.order, t.teller)+1)
		if names {
			teller = g.players[t.teller].name
		}
		if t.picked.IsZero() {
			why, _ := g.whyNotPicked(i, now)
			fmt.Fprintf(tw, "  %d\t%s\t-\t%s\t-\t%d\n", i+1, teller, why, t.maybeGuesses+t.chat)
			continue
		}
		right := "nobody"
		if len(t.right) > 0 {
			times := []string{}
			for _, d := range t.right {
				times = append(times, seconds(d))
			}
			right = strings.Join(times, " ")
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%s %s\t%s\t%d\n", i+1, teller, seconds(t.picked.Sub(t.created)), t.word, strings.TrimSpace(t.board), right, t.maybeGuesses+t.chat)
	}
}

func seconds(d time.Duration) string { return fmt.Sprintf("%.1fs", d.Seconds()) }

func percent(n, of int) string { return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(of)) }

func spread(ds []time.Duration) string {
	if len(ds) == 0 {
		return "-"
	}
	ds = slices.Sorted(slices.Values(ds))
	median := (ds[(len(ds)-1)/2] + ds[len(ds)/2]) / 2
	return fmt.Sprintf("median %s, slowest %s", seconds(median), seconds(ds[len(ds)-1]))
}

func countEach(items []string, format string) []string {
	count := map[string]int{}
	order := []string{}
	for _, item := range items {
		if count[item]++; count[item] == 1 {
			order = append(order, item)
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return count[b] - count[a] })
	for i, item := range order {
		order[i] = fmt.Sprintf(format, count[item], item)
	}
	return order
}

func loadGames(ctx context.Context, db *sql.DB, showOwnWords bool) ([]*statGame, error) {
	idleKnown, err := repository.HasColumn(db, "game_turns", "hinted_at")
	if err != nil {
		return nil, err
	}
	word, idle := "w.word", "NULL, '', 0"
	if idleKnown {
		idle = "t.hinted_at, t.end_reason, t.auto_picked"
	}
	if typed, err := repository.HasColumn(db, "word_lists", "private"); err != nil {
		return nil, err
	} else if typed && !showOwnWords {
		word = "CASE WHEN l.private THEN '(own word)' ELSE w.word END"
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	each := func(query string, scan func(*sql.Rows) error) error {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}

	games, byID := []*statGame{}, map[string]*statGame{}
	err = each(`SELECT id, rounds, created_at, finished_at FROM games ORDER BY created_at, rowid`, func(rows *sql.Rows) error {
		g := &statGame{idleKnown: idleKnown, players: map[string]statPlayer{}}
		if err := rows.Scan(&g.id, &g.rounds, repository.TimeColumn(&g.created), repository.TimeColumn(&g.finished)); err != nil {
			return err
		}
		g.seen(g.created)
		games, byID[g.id] = append(games, g), g
		return nil
	})
	if err != nil {
		return nil, err
	}

	err = each(`SELECT p.game_id, p.player_id, u.nickname, p.state = 'inactive', p.joined_at
		FROM players p JOIN users u ON u.id = p.player_id ORDER BY p.joined_at, p.rowid`, func(rows *sql.Rows) error {
		var gameID, id string
		var p statPlayer
		var joined time.Time
		if err := rows.Scan(&gameID, &id, &p.name, &p.left, repository.TimeColumn(&joined)); err != nil {
			return err
		}
		g := byID[gameID]
		g.players[id] = p
		g.order = append(g.order, id)
		g.seen(joined)
		return nil
	})
	if err != nil {
		return nil, err
	}

	turns := map[string]*statTurn{}
	err = each(`SELECT t.id, t.game_id, t.teller_id, COALESCE(`+word+`, ''), t.emoji_hint, t.created_at, t.started_at, t.ended_at, `+idle+`
		FROM game_turns t LEFT JOIN words w ON w.id = t.word_id LEFT JOIN word_lists l ON l.id = w.list_id ORDER BY t.created_at, t.rowid`, func(rows *sql.Rows) error {
		t := &statTurn{}
		var gameID string
		if err := rows.Scan(&t.id, &gameID, &t.teller, &t.word, &t.board, repository.TimeColumn(&t.created), repository.TimeColumn(&t.picked),
			repository.TimeColumn(&t.ended), repository.TimeColumn(&t.firstEmoji), &t.endReason, &t.autoPicked); err != nil {
			return err
		}
		g := byID[gameID]
		g.turns, turns[t.id] = append(g.turns, t), t
		g.seen(t.created)
		g.seen(t.picked)
		g.seen(t.ended)
		return nil
	})
	if err != nil {
		return nil, err
	}

	type turnAndPlayer [2]string
	solved := map[turnAndPlayer]bool{}
	err = each(`SELECT m.game_id, COALESCE(m.turn_id, ''), m.player_id, m.created_at, EXISTS (
			SELECT 1 FROM game_scores s WHERE s.message_id = m.id AND s.player_id = m.player_id AND s.score > 0)
		FROM messages m ORDER BY m.created_at, m.rowid`, func(rows *sql.Rows) error {
		var gameID, turnID, playerID string
		var at time.Time
		var right bool
		if err := rows.Scan(&gameID, &turnID, &playerID, repository.TimeColumn(&at), &right); err != nil {
			return err
		}
		byID[gameID].seen(at)
		t := turns[turnID]
		if t == nil {
			return nil
		}
		couldGuess := !t.picked.IsZero() && !at.Before(t.picked) && (t.ended.IsZero() || at.Before(t.ended)) &&
			playerID != t.teller && !solved[turnAndPlayer{turnID, playerID}]
		switch {
		case right:
			solved[turnAndPlayer{turnID, playerID}] = true
			t.right = append(t.right, at.Sub(t.picked))
		case couldGuess:
			t.maybeGuesses++
		default:
			t.chat++
		}
		return nil
	})
	return games, err
}

func (g *statGame) seen(t time.Time) {
	if t.After(g.lastSeen) {
		g.lastSeen = t
	}
}
