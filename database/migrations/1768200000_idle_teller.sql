-- When the first emoji of the turn came. Stays set when the board is cleared.
ALTER TABLE game_turns ADD COLUMN hinted_at INT;
-- Why a turn was cut short: 'idle' or 'skipped'. Empty for every other end.
ALTER TABLE game_turns ADD COLUMN end_reason TEXT NOT NULL DEFAULT '';
-- 1 if the teller did not choose the word themselves.
ALTER TABLE game_turns ADD COLUMN auto_picked INT NOT NULL DEFAULT 0;
