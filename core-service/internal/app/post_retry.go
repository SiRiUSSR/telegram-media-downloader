package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/botnick/telegram-media-downloader/core-service/internal/telegram"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"io"
	"strings"
	"time"
)

// Preserve a pending archive fetch when the normal download queue replaces its
// payload on edit. Only sessions already running in the collector are used.
func (a *App) retryArchive(ctx context.Context) error {
	var ch, account, key string
	var id int
	var body []byte
	err := a.db.Reader.QueryRowContext(ctx, `SELECT channel_id,account_id,message_id,media_id,body FROM archive_pending_media p WHERE retry_at<=? AND (SELECT paused FROM tgdl_queue_state WHERE id=1)=0 AND NOT EXISTS (SELECT 1 FROM tgdl_work w WHERE w.group_id=p.channel_id AND w.message_id=p.message_id AND (w.paused<>0 OR w.error='cancelled by queue action' OR (w.identity=p.media_id AND w.status IN ('pending','processing')))) ORDER BY retry_at LIMIT 1`, time.Now().Unix()).Scan(&ch, &account, &id, &key, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	where := " WHERE channel_id=? AND message_id=? AND media_id=?"
	var needed bool
	err = a.db.Reader.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM archive_items i JOIN archive_snapshots s ON i.snapshot_id=s.id JOIN archive_posts p ON s.post_id=p.id WHERE p.channel_id=? AND i.message_id=? AND i.media_id=? AND i.file_sha256 IS NULL)`, ch, id, key).Scan(&needed)
	if err != nil {
		return err
	}
	if !needed {
		_, err = a.db.Writer.ExecContext(ctx, "DELETE FROM archive_pending_media"+where, ch, id, key)
		return err
	}
	deferRetry := func(d time.Duration) error {
		_, err := a.db.Writer.ExecContext(ctx, "UPDATE archive_pending_media SET retry_at=?"+where, time.Now().Add(d).Unix(), ch, id, key)
		return err
	}
	if err = deferRetry(5 * time.Minute); err != nil {
		return err
	}
	session, err := a.monitor.OpenURL(ctx, account)
	if err != nil {
		return nil
	}
	defer session.Close()
	var m tg.Message
	if err = m.Decode(&bin.Buffer{Buf: body}); err != nil {
		return err
	}
	media, err := telegram.MessageAttachment(&m)
	if err != nil {
		return err
	}
	if media.Identity.Key() != key {
		return errors.New("archive media identity mismatch")
	}
	err = a.saveArchiveBytes(ctx, ch, id, key, "", func(w io.Writer) error { return session.DownloadArchive(media, w) })
	if err != nil && strings.Contains(strings.ToUpper(err.Error()), "FILE_REFERENCE") {
		dialog, e := session.Resolve(ch)
		if e == nil {
			fresh, readErr := session.Read(dialog, id)
			if readErr == nil && fresh != nil {
				updated, mediaErr := telegram.MessageAttachment(fresh.Message)
				if mediaErr == nil && updated.Identity.Key() == key {
					err = a.saveArchiveBytes(ctx, ch, id, key, "", func(w io.Writer) error { return session.DownloadArchive(updated, w) })
				}
			}
		}
	}
	if d, ok := tgerr.AsFloodWait(err); ok {
		if e := deferRetry(d + time.Second); e != nil {
			return e
		}
	}
	return err
}

func (a *App) runArchiveRetries() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			for n := 0; n < 100 && a.ctx.Err() == nil; n++ {
				var due bool
				if err := a.db.Reader.QueryRowContext(a.ctx, "SELECT EXISTS(SELECT 1 FROM archive_pending_media WHERE retry_at<=?)", time.Now().Unix()).Scan(&due); err != nil || !due {
					break
				}
				if err := a.retryArchive(a.ctx); err != nil {
					if a.ctx.Err() == nil && a.output != nil {
						fmt.Fprintf(a.output, "archive retry: %v\n", err)
					}
					break
				}
			}
		}
	}
}
