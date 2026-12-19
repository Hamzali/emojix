-- A game lasts until everyone has told `rounds` times; finished_at marks the end
-- and next_game_id is the rematch everybody is sent to.
ALTER TABLE games ADD COLUMN rounds INT NOT NULL DEFAULT 2;
ALTER TABLE games ADD COLUMN finished_at INT;
ALTER TABLE games ADD COLUMN next_game_id TEXT REFERENCES games(id);

-- Rounds that were over when the player took the seat. They count as told, so a
-- late joiner does not have to catch up on them.
ALTER TABLE players ADD COLUMN rounds_missed INT NOT NULL DEFAULT 0;
