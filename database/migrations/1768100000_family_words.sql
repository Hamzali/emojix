-- Lists are offered by position, then title. A list with a mix_id is also part
-- of that mix. A private one holds the words typed for one game and its rematches.
ALTER TABLE word_lists ADD COLUMN position INT NOT NULL DEFAULT 100;
ALTER TABLE word_lists ADD COLUMN mix_id TEXT REFERENCES word_lists(id);
ALTER TABLE word_lists ADD COLUMN private INT NOT NULL DEFAULT 0;

-- Other names that are right answers too, split by "|".
ALTER TABLE words ADD COLUMN alternatives TEXT NOT NULL DEFAULT '';

-- Retired words are not offered any more, but old turns still point at them.
-- These four held back normal chat while they were being guessed.
ALTER TABLE words ADD COLUMN retired INT NOT NULL DEFAULT 0;
UPDATE words SET retired = 1 WHERE (id, word) IN (VALUES ('a33', 'Nobody'), ('a46', 'Drive'), ('s10', 'Her'), ('g48', 'Ice'));

-- Finds the games a rematch follows, to offer the words not played there first.
CREATE INDEX idx_games_next_game ON games (next_game_id);
