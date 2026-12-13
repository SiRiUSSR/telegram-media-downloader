package posts

import (
	"context"
	"database/sql"
	"github.com/botnick/telegram-media-downloader/core-service/internal/store"
	"testing"
)

func TestPublicationDateSurvivesEdits(t *testing.T) {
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
	o := Observation{Channel: "channel", Kind: "message", ID: 1, Date: 100, PublishedAt: 50, Items: []Item{{MessageID: 1, Caption: "first"}}}
	if _, err = Apply(ctx, db, o); err != nil {
		t.Fatal(err)
	}
	o.Date = 200
	o.PublishedAt = 150
	o.Items[0].Caption = "edited"
	if _, err = Apply(ctx, db, o); err != nil {
		t.Fatal(err)
	}
	var date int64
	if err = db.QueryRow("SELECT published_at FROM telegram_publication_dates WHERE channel_id='channel' AND message_id=1").Scan(&date); err != nil {
		t.Fatal(err)
	}
	if date != 50 {
		t.Fatalf("publication date changed: %d", date)
	}
}
