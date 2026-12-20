-- Set when somebody presses Start; until then players gather in the waiting room.
ALTER TABLE games ADD COLUMN started_at INT;
UPDATE games SET started_at = created_at WHERE id IN (SELECT game_id FROM game_turns);
