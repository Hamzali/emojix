package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSourceStamp_seesEmbeddedFiles(t *testing.T) {
	inEmptyDir(t)
	for _, name := range []string{"a.go", "template/a.gohtml", "static/style/a.css", "static/script/a.js", "emoji/emoji.json", "database/migrations/a.sql"} {
		before := sourceStamp()
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if sourceStamp() == before {
			t.Errorf("%s would not trigger a reload", name)
		}
	}
	before := sourceStamp()
	for _, name := range []string{"emojix.db", "emojix.db-wal", "e2e/test-results/a.json"} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if sourceStamp() != before {
		t.Error("a database or test result must not trigger a reload")
	}
}
