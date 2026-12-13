package store

import (
	"context"
	"database/sql"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

// Completed queue payloads retain the original Telegram timestamp, even if
// the message was edited before its first download.
func backfillPublicationDates(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT w.group_id,w.message_id,w.body FROM tgdl_work w LEFT JOIN telegram_publication_dates p ON p.channel_id=w.group_id AND p.message_id=w.message_id WHERE p.message_id IS NULL AND w.origin<>'stories' AND length(w.body)>0`)
	if err != nil {
		return err
	}
	type dated struct {
		channel  string
		id, date int
	}
	var dates []dated
	for rows.Next() {
		var channel string
		var id int
		var body []byte
		if err = rows.Scan(&channel, &id, &body); err != nil {
			rows.Close()
			return err
		}
		var m tg.Message
		if m.Decode(&bin.Buffer{Buf: body}) == nil && m.ID == id && m.Date > 0 {
			dates = append(dates, dated{channel, id, m.Date})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range dates {
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO telegram_publication_dates(channel_id,message_id,published_at) VALUES(?,?,?)", d.channel, d.id, d.date); err != nil {
			return err
		}
	}
	return tx.Commit()
}
