package posts

import (
	"context"
	"database/sql"
	"github.com/botnick/telegram-media-downloader/core-service/internal/store"
	"testing"
)

func TestMemberClockRejectsOutOfOrderPTS(t *testing.T) {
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
	put := func(id int, date int64, pts int, text string) {
		t.Helper()
		_, err := Apply(ctx, db, Observation{Channel: "c", Kind: "album", ID: 1, Date: date, PTS: pts, Items: []Item{{MessageID: id, Caption: text}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	put(1, 10, 10, "first")
	put(2, 30, 30, "second")
	put(1, 20, 20, "edited first")
	put(1, 20, 22, "latest")
	put(1, 20, 21, "late old event")
	var text string
	if err = db.QueryRow("SELECT caption FROM archive_items i JOIN archive_snapshots s ON i.snapshot_id=s.id WHERE s.is_current=1 AND message_id=1").Scan(&text); err != nil {
		t.Fatal(err)
	}
	if text != "latest" {
		t.Fatalf("got %q", text)
	}
}
