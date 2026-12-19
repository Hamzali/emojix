-- Built-in words whose spelling made the right guess fail. Matching the old text
-- leaves words alone that were edited since.
UPDATE words SET word = 'Philosopher''s Stone' WHERE id = 'h42' AND word = 'Philosopher Stone';
UPDATE words SET word = 'Azkaban' WHERE id = 'h46' AND word = 'Azakaban';
UPDATE words SET word = 'Night''s Watch' WHERE id = 'g44' AND word = 'Night Watch';
