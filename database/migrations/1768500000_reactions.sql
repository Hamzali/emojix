-- Who liked the story of a turn. Only the first reaction of a player is kept:
-- they decide an award, and a story is not better because someone taps a lot.
CREATE TABLE reactions (
	turn_id TEXT NOT NULL,
	player_id TEXT NOT NULL,
	PRIMARY KEY (turn_id, player_id),
	FOREIGN KEY (turn_id) REFERENCES game_turns(id),
	FOREIGN KEY (player_id) REFERENCES users(id)
) WITHOUT ROWID;
