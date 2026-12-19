-- Every request looks these up, and only the id columns had an index.
CREATE INDEX players_game ON players(game_id);
CREATE INDEX players_player ON players(player_id);
CREATE INDEX messages_game ON messages(game_id);
CREATE INDEX game_scores_game ON game_scores(game_id);
CREATE INDEX game_turns_game_created ON game_turns(game_id, created_at);
