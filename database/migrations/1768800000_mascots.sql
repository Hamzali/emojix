ALTER TABLE users ADD COLUMN mascot TEXT NOT NULL DEFAULT 'jole';
UPDATE users SET mascot = CASE
	WHEN avatar IN ('🙂', '🦊') THEN 'jole'
	WHEN avatar IN ('😎', '🐻') THEN 'limon'
	WHEN avatar IN ('🤓', '🐼') THEN 'boncuk'
	WHEN avatar IN ('🥳', '🐨') THEN 'pofuduk'
	WHEN avatar IN ('🤠', '🐯') THEN 'yayli'
	WHEN avatar IN ('😜', '🦁') THEN 'kopru'
	WHEN avatar IN ('🤖', '🐸') THEN 'karpuz'
	WHEN avatar IN ('👻', '🐵') THEN 'zipzip'
	WHEN avatar IN ('👽', '🐧') THEN 'komur'
	WHEN avatar IN ('🤡', '🦉') THEN 'tost'
	WHEN avatar IN ('🐱', '🦄') THEN 'ponpon'
	WHEN avatar IN ('🐶', '🐙') THEN 'corap'
	ELSE 'jole'
END;
ALTER TABLE users DROP COLUMN avatar;
ALTER TABLE users RENAME COLUMN mascot TO avatar;
