-- A game lasts until everyone has told `rounds` times; finished_at marks the end
-- and next_game_id is the rematch everybody is sent to.
ALTER TABLE games ADD COLUMN rounds INT NOT NULL DEFAULT 2;
ALTER TABLE games ADD COLUMN finished_at INT;
ALTER TABLE games ADD COLUMN next_game_id TEXT REFERENCES games(id);
