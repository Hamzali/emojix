-- How much time turns take: 'relaxed', 'normal' or 'fast', see usecase.Paces.
ALTER TABLE games ADD COLUMN pace TEXT NOT NULL DEFAULT 'normal';
