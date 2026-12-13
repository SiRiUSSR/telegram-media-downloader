// Package posts stores Telegram publications independently of download jobs.
package posts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"time"
)

type Item struct {
	MessageID                   int
	Caption, MediaKind, MediaID string
}
type Observation struct {
	Channel, Kind string
	ID, Date      int64
	PTS           int
	PublishedAt   int64
	Items         []Item
	Removed       []int
}
type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func History(ctx context.Context, q queryer) (bool, error) {
	var on bool
	err := q.QueryRowContext(ctx, "SELECT COALESCE((SELECT value FROM kv WHERE key='archive.history'),'true')='true'").Scan(&on)
	return on, err
}
func SetHistory(ctx context.Context, db *sql.DB, on bool) error {
	_, err := db.ExecContext(ctx, "INSERT INTO kv(key,value,updated_at) VALUES('archive.history',?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at", fmt.Sprint(on), time.Now().Unix())
	return err
}

func Apply(ctx context.Context, db *sql.DB, o Observation) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := ApplyTx(ctx, tx, o)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func ApplyTx(ctx context.Context, tx *sql.Tx, o Observation) (int64, error) {
	if o.Channel == "" || o.ID == 0 || (len(o.Items) == 0 && len(o.Removed) == 0) {
		return 0, errors.New("incomplete post observation")
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO archive_posts(channel_id,key_kind,source_id) VALUES(?,?,?) ON CONFLICT DO NOTHING", o.Channel, o.Kind, o.ID)
	if err != nil {
		return 0, err
	}
	var post, current, sourceDate int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM archive_posts WHERE channel_id=? AND key_kind=? AND source_id=?", o.Channel, o.Kind, o.ID).Scan(&post)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, "SELECT id,source_date FROM archive_snapshots WHERE post_id=? AND is_current=1", post).Scan(&current, &sourceDate)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	on, err := History(ctx, tx)
	if err != nil {
		return 0, err
	}
	before := map[int]Item{}
	hashes := map[int]sql.NullString{}
	rows, err := tx.QueryContext(ctx, "SELECT message_id,caption,media_kind,media_id,file_sha256 FROM archive_items WHERE snapshot_id=?", current)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var i Item
		var h sql.NullString
		if err = rows.Scan(&i.MessageID, &i.Caption, &i.MediaKind, &i.MediaID, &h); err != nil {
			rows.Close()
			return 0, err
		}
		before[i.MessageID] = i
		hashes[i.MessageID] = h
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	after := maps.Clone(before)
	changedExisting := false
	for _, i := range o.Items {
		if o.PublishedAt > 0 {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO telegram_publication_dates(channel_id,message_id,published_at) VALUES(?,?,?)", o.Channel, i.MessageID, o.PublishedAt); err != nil {
				return 0, err
			}
		}
		old, ok := before[i.MessageID]
		if o.Date > 0 {
			r, e := tx.ExecContext(ctx, `INSERT INTO archive_message_clocks(channel_id,message_id,observed_source_date,source_pts) VALUES(?,?,?,?)
                ON CONFLICT(channel_id,message_id) DO UPDATE SET observed_source_date=excluded.observed_source_date,
                source_pts=CASE WHEN excluded.source_pts>0 THEN excluded.source_pts ELSE archive_message_clocks.source_pts END
                WHERE excluded.observed_source_date>archive_message_clocks.observed_source_date OR
                (excluded.observed_source_date=archive_message_clocks.observed_source_date AND
                (excluded.source_pts=0 OR excluded.source_pts>=archive_message_clocks.source_pts))`, o.Channel, i.MessageID, o.Date, o.PTS)
			if e != nil {
				return 0, e
			}
			n, e := r.RowsAffected()
			if e != nil {
				return 0, e
			}
			if n == 0 {
				continue
			}
		}
		if ok && i != old {
			changedExisting = true
		}
		if ok && old.MediaID != i.MediaID {
			delete(hashes, i.MessageID)
		}
		after[i.MessageID] = i
	}
	if on && (len(o.Items) == 0 || o.Date >= sourceDate) {
		for _, id := range o.Removed {
			if _, ok := after[id]; ok {
				delete(after, id)
				changedExisting = true
			}
		}
	}
	if len(after) == 0 || maps.Equal(before, after) {
		return post, nil
	}
	if current != 0 && on && changedExisting {
		if _, err = tx.ExecContext(ctx, "UPDATE archive_snapshots SET is_current=0 WHERE id=?", current); err != nil {
			return 0, err
		}
		current = 0
	}
	if current == 0 {
		res, e := tx.ExecContext(ctx, "INSERT INTO archive_snapshots(post_id,observed_at,source_date,is_current) VALUES(?,?,?,1)", post, time.Now().Unix(), max(o.Date, sourceDate))
		if e != nil {
			return 0, e
		}
		current, err = res.LastInsertId()
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE archive_snapshots SET source_date=MAX(source_date,?),observed_at=? WHERE id=?", o.Date, time.Now().Unix(), current)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM archive_items WHERE snapshot_id=?", current)
		}
	}
	if err != nil {
		return 0, err
	}
	for _, i := range after {
		_, err = tx.ExecContext(ctx, "INSERT INTO archive_messages(channel_id,message_id,post_id) VALUES(?,?,?) ON CONFLICT DO NOTHING", o.Channel, i.MessageID, post)
		if err != nil {
			return 0, err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO archive_items(snapshot_id,message_id,caption,media_kind,media_id,file_sha256) VALUES(?,?,?,?,?,?)", current, i.MessageID, i.Caption, i.MediaKind, i.MediaID, hashes[i.MessageID])
		if err != nil {
			return 0, err
		}
	}
	return post, nil
}
