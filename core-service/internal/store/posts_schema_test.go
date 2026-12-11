package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestArchivePostKeysAreScopedToChannelAndKind(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := RunMigrations(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	const insert = "INSERT INTO archive_posts(channel_id, key_kind, source_id) VALUES (?, ?, ?)"
	for _, pair := range [][2]string{{"a", "message"}, {"b", "message"}, {"a", "album"}} {
		if _, err := db.Exec(insert, pair[0], pair[1], 7); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(insert, "a", "message", 7); err == nil {
		t.Fatal("duplicate post in the same channel")
	}
}
