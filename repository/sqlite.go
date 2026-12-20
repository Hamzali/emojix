package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"emojix/model"
	"encoding/hex"
	"time"
)

func NewUnitOfWorkFactory(db *sql.DB) UnitOfWorkFactory {
	return &sqliteUnitOfWorkFactory{db}
}

type sqliteUnitOfWorkFactory struct {
	db *sql.DB
}

func (uowf *sqliteUnitOfWorkFactory) New(ctx context.Context) (UnitOfWork, error) {
	tx, err := uowf.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &sqliteUnitOfWork{tx}, nil
}

type sqliteUnitOfWork struct {
	*sql.Tx
}

func (uow *sqliteUnitOfWork) GameRepository() GameRepository {
	return NewGameRepository(uow.Tx)
}

func (uow *sqliteUnitOfWork) WordRepository() WordRepository {
	return NewWordRepository(uow.Tx)
}

func generateRandomID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

type sqliteUserRepository struct {
	db DBTX
}

func NewUserRepository(db DBTX) UserRepository {
	return &sqliteUserRepository{db: db}
}

func userColumns(u *model.User) []any {
	return []any{&u.ID, &u.Nickname, &u.Avatar, TimeColumn(&u.CreatedAt), TimeColumn(&u.UpdatedAt)}
}

func (r *sqliteUserRepository) FindByID(ctx context.Context, id string) (model.User, error) {
	return findOne(ctx, r.db, userColumns, "SELECT id, nickname, avatar, created_at, updated_at FROM users WHERE id = ?", id)
}

func (r *sqliteUserRepository) CreateOrUpdate(ctx context.Context, id string, params UserCreateOrUpdateParams) error {
	now := time.Now().UnixMicro()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO users (id, nickname, avatar, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET nickname = excluded.nickname, avatar = excluded.avatar, updated_at = excluded.updated_at`,
		id, params.Nickname, params.Avatar, now, now)
	return err
}

func (r *sqliteUserRepository) GameIDs(ctx context.Context, userID string) ([]string, error) {
	return findAll(ctx, r.db, func(id *string) []any { return []any{id} },
		"SELECT DISTINCT game_id FROM players WHERE player_id = ?", userID)
}

type sqliteGameRepository struct {
	db DBTX
}

func NewGameRepository(db DBTX) GameRepository {
	return &sqliteGameRepository{db: db}
}

func gameColumns(g *model.Game) []any {
	return []any{&g.ID, &g.ListID, &g.Rounds, &g.Pace, TimeColumn(&g.StartedAt), TimeColumn(&g.FinishedAt),
		&g.NextGameID, TimeColumn(&g.CreatedAt), TimeColumn(&g.UpdatedAt)}
}

func (r *sqliteGameRepository) FindByID(ctx context.Context, id string) (model.Game, error) {
	return findOne(ctx, r.db, gameColumns, `
		SELECT id, COALESCE(list_id, ''), rounds, pace, started_at, finished_at,
			COALESCE(next_game_id, ''), created_at, updated_at
		FROM games WHERE id = ?`, id)
}

func (r *sqliteGameRepository) Create(ctx context.Context, listID string, rounds int, pace string) (model.Game, error) {
	now := time.Now()
	game := model.Game{ID: generateRandomID(), ListID: listID, Rounds: rounds, Pace: pace, UpdatedAt: now, CreatedAt: now}
	_, err := r.db.ExecContext(ctx, "INSERT INTO games (id, list_id, rounds, pace, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		game.ID, listID, rounds, pace, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return model.Game{}, err
	}
	return game, nil
}

func (r *sqliteGameRepository) SetPlayerState(ctx context.Context, gameID string, userID string, state model.PlayerState) error {
	_, err := r.db.ExecContext(ctx, "UPDATE players SET state = ? WHERE game_id = ? AND player_id = ?", state, gameID, userID)
	return err
}

func (r *sqliteGameRepository) AddPlayer(ctx context.Context, gameID string, userID string) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO players (game_id, player_id, state, joined_at) VALUES (?, ?, ?, ?)",
		gameID, userID, model.ActivePlayerState, time.Now().UnixMicro())
	return err
}

func playerColumns(p *model.Player) []any {
	return []any{&p.ID, &p.Nickname, &p.Avatar, &p.State, &p.RoundsMissed, TimeColumn(&p.JoinedAt)}
}

func (r *sqliteGameRepository) GetPlayers(ctx context.Context, gameID string) ([]model.Player, error) {
	return findAll(ctx, r.db, playerColumns, `
		SELECT u.id, u.nickname, u.avatar, p.state, p.rounds_missed, p.joined_at
		FROM players p
		JOIN users u ON p.player_id = u.id
		WHERE p.game_id = ?`, gameID)
}

func messageColumns(m *model.Message) []any {
	return []any{&m.ID, &m.PlayerID, &m.TurnID, &m.Content, TimeColumn(&m.CreatedAt)}
}

func (r *sqliteGameRepository) GetMessages(ctx context.Context, gameID string) ([]model.Message, error) {
	return findAll(ctx, r.db, messageColumns, `
		SELECT id, player_id, turn_id, content, created_at
		FROM messages
		WHERE game_id = ?
		ORDER BY created_at, rowid`, gameID)
}

func (r *sqliteGameRepository) SendMessage(ctx context.Context, gameID string, turnID string, userID string, content string) (model.Message, error) {
	id := model.LineID(ctx)
	if id == "" {
		id = generateRandomID()
	}
	now := time.Now().Truncate(time.Microsecond)
	isNew, err := changedRow(ctx, r.db,
		"INSERT INTO messages (id, game_id, turn_id, player_id, content, created_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING",
		id, gameID, turnID, userID, content, now.UnixMicro(),
	)
	if err != nil {
		return model.Message{}, err
	}
	if !isNew {
		var sentAgain bool
		err := r.db.QueryRowContext(ctx,
			"SELECT game_id = ? AND player_id = ? AND content = ? FROM messages WHERE id = ?",
			gameID, userID, content, id,
		).Scan(&sentAgain)
		if err != nil {
			return model.Message{}, err
		}
		if sentAgain {
			return model.Message{}, ErrLineStored
		}
		return r.SendMessage(model.WithLineID(ctx, ""), gameID, turnID, userID, content)
	}
	return model.Message{ID: id, PlayerID: userID, TurnID: turnID, Content: content, CreatedAt: now}, nil
}

func turnColumns(t *model.GameTurn) []any {
	return []any{&t.ID, &t.GameID, &t.WordID, &t.TellerID, &t.OptionA, &t.OptionB, &t.OptionC, &t.EmojiHint,
		TimeColumn(&t.CreatedAt), TimeColumn(&t.StartedAt), TimeColumn(&t.EndedAt), TimeColumn(&t.HintedAt),
		&t.EndReason, &t.AutoPicked, &t.Pace}
}

func (r *sqliteGameRepository) GetLatestTurn(ctx context.Context, gameID string) (model.GameTurn, error) {
	return findOne(ctx, r.db, turnColumns, `
		SELECT id, game_id, COALESCE(word_id, ''), teller_id, option_a, option_b, option_c, emoji_hint,
			created_at, started_at, ended_at, hinted_at,
			end_reason, auto_picked, (SELECT pace FROM games WHERE id = game_id)
		FROM game_turns WHERE game_id = ? ORDER BY created_at DESC LIMIT 1`, gameID)
}

func (r *sqliteGameRepository) AddTurn(ctx context.Context, params AddTurnParams) (model.GameTurn, error) {
	turn := model.GameTurn{
		ID:        generateRandomID(),
		GameID:    params.GameID,
		TellerID:  params.TellerID,
		OptionA:   params.OptionA,
		OptionB:   params.OptionB,
		OptionC:   params.OptionC,
		CreatedAt: time.Now(),
	}
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO game_turns (id, game_id, teller_id, option_a, option_b, option_c, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		turn.ID, turn.GameID, turn.TellerID, turn.OptionA, turn.OptionB, turn.OptionC, turn.CreatedAt.UnixMicro(),
	)
	if err != nil {
		return model.GameTurn{}, err
	}
	return turn, nil
}

func (r *sqliteGameRepository) SetTurnWord(ctx context.Context, turnID string, wordID string) error {
	return r.startTurn(ctx, turnID, wordID, false)
}

func (r *sqliteGameRepository) AutoPickWord(ctx context.Context, turnID string, wordID string) error {
	return r.startTurn(ctx, turnID, wordID, true)
}

func (r *sqliteGameRepository) startTurn(ctx context.Context, turnID, wordID string, autoPicked bool) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE game_turns SET word_id = ?, started_at = ?, auto_picked = ? WHERE id = ? AND word_id IS NULL",
		wordID, time.Now().UnixMicro(), autoPicked, turnID,
	)
	return err
}

func (r *sqliteGameRepository) EndTurn(ctx context.Context, turnID string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE game_turns SET ended_at = ? WHERE id = ?", time.Now().UnixMicro(), turnID)
	return err
}

func scoreColumns(s *model.Score) []any {
	return []any{&s.PlayerID, &s.MessageID, &s.GameID, &s.TurnID, &s.Score, TimeColumn(&s.CreatedAt)}
}

func (r *sqliteGameRepository) GetScores(ctx context.Context, gameID string) ([]model.Score, error) {
	return findAll(ctx, r.db, scoreColumns, `
		SELECT player_id, message_id, game_id, turn_id, score, created_at
		FROM game_scores
		WHERE game_id = ?`, gameID)
}

func (r *sqliteGameRepository) AddScore(ctx context.Context, gameID string, userID string, messageID string, turnID string, score int) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO game_scores (game_id, player_id, message_id, turn_id, score, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		gameID, userID, messageID, turnID, score, time.Now().UnixMicro())
	return err
}
