package posts

import (
	"context"
	"database/sql"
	"github.com/botnick/telegram-media-downloader/core-service/internal/store"
	"testing"
)

func TestVersions(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = store.RunMigrations(ctx, db); err != nil {
		t.Fatal(err)
	}
	o := Observation{Channel: "a", Kind: "album", ID: 55, Items: []Item{{MessageID: 5, Caption: "old"}, {MessageID: 6}}}
	apply := func() {
		t.Helper()
		if _, err := Apply(ctx, db, o); err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string, expected int) {
		t.Helper()
		var got int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&got); err != nil || got != expected {
			t.Fatalf("%s count=%d want=%d err=%v", table, got, expected, err)
		}
	}
	apply()
	apply()
	count("archive_snapshots", 1)
	o.Items[0].Caption = "new"
	apply()
	count("archive_snapshots", 2)
	if err := SetHistory(ctx, db, false); err != nil {
		t.Fatal(err)
	}
	o.Items = o.Items[:1]
	o.Removed = []int{6}
	o.Items[0].Caption = "latest"
	apply()
	count("archive_snapshots", 2)
	count("archive_items", 4)
	if err := SetHistory(ctx, db, true); err != nil {
		t.Fatal(err)
	}
	o.Items[0].Caption = "again"
	apply()
	count("archive_snapshots", 3)
	count("archive_items", 5)
}
