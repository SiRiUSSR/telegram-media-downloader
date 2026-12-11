package app

import (
	"context"
	"errors"
	"github.com/botnick/telegram-media-downloader/core-service/internal/engine"
	"github.com/botnick/telegram-media-downloader/core-service/internal/posts"
	"github.com/botnick/telegram-media-downloader/core-service/internal/telegram"
	"github.com/gotd/td/tg"
)

func (a *App) rescanAlbum(ctx context.Context, session *engine.MessageSession, dialog telegram.Dialog, channel string, seen *tg.Message) error {
	rows, err := a.db.Reader.QueryContext(ctx, `SELECT i.message_id FROM archive_posts p JOIN archive_snapshots s ON s.post_id=p.id AND s.is_current=1 JOIN archive_items i ON i.snapshot_id=s.id WHERE p.channel_id=? AND p.key_kind='album' AND p.source_id=? AND i.message_id<>?`, channel, seen.GroupedID, seen.ID)
	if err != nil {
		return err
	}
	var ids, removed []int
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		for {
			_, e := session.Read(dialog, id)
			if errors.Is(e, telegram.ErrDeletedMessage) {
				removed = append(removed, id)
				break
			}
			if e == nil {
				break
			}
			waited, waitErr := waitHistoryFlood(ctx, e)
			if waitErr != nil {
				return waitErr
			}
			if !waited {
				return e
			}
		}
	}
	if len(removed) > 0 {
		return posts.RemoveMembers(ctx, a.db.Writer, channel, removed)
	}
	return nil
}
