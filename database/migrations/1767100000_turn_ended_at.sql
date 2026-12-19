-- Set when everyone guessed the word before the time was up.
ALTER TABLE game_turns ADD COLUMN ended_at INT;
