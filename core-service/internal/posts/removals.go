package posts

import (
	"context"
	"database/sql"
	"errors"
)

// RemoveMembers uses only explicit channel-scoped deletion evidence. A delete
// covering every member leaves the current local post intact.
func RemoveMembers(ctx context.Context, db *sql.DB, channel string, ids []int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	on, err := History(ctx, tx)
	if err != nil || !on {
		return err
	}
	groups := map[int64][]int{}
	for _, id := range ids {
		var album int64
		err = tx.QueryRowContext(ctx, "SELECT p.source_id FROM archive_messages m JOIN archive_posts p ON p.id=m.post_id WHERE m.channel_id=? AND m.message_id=? AND p.key_kind='album'", channel, id).Scan(&album)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		groups[album] = append(groups[album], id)
	}
	for id, removed := range groups {
		if _, err = ApplyTx(ctx, tx, Observation{Channel: channel, Kind: "album", ID: id, Removed: removed}); err != nil {
			return err
		}
	}
	return tx.Commit()
}
