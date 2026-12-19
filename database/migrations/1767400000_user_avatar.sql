-- Players from before avatars existed get a neutral face they can change.
ALTER TABLE users ADD COLUMN avatar TEXT NOT NULL DEFAULT '🙂';
