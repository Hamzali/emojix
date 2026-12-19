package main

import (
	"os"
	"testing"
)

func TestSourceStamp_seesEmbeddedFiles(t *testing.T) {
	inEmptyDir(t)
	for _, name := range []string{"a.go", "a.gohtml", "a.css", "a.sql"} {
		before := sourceStamp()
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if sourceStamp() == before {
			t.Errorf("%s would not trigger a reload", name)
		}
	}
	before := sourceStamp()
	if err := os.WriteFile("emojix.db", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if sourceStamp() != before {
		t.Error("a database write must not trigger a reload")
	}
}
