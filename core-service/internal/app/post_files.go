package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/botnick/telegram-media-downloader/core-service/internal/download"
	"github.com/botnick/telegram-media-downloader/core-service/internal/posts"
	"github.com/gotd/td/tg"
	"io"
	"os"
	"path/filepath"
)

// The archive owns a content-addressed copy outside the rotating download library.
func (a *App) archiveDownload(ctx context.Context, channel string, m *tg.Message, r download.Record) error {
	o, ok := posts.FromMessage(channel, m)
	if !ok || o.Items[0].MediaKind == "" {
		return nil
	}
	// Delayed workers may finish after a subsequent Telegram edit. Attach the
	// bytes to the observed identity without replaying that old edit.
	var known bool
	if err := a.db.Reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM archive_messages WHERE channel_id=? AND message_id=?)", channel, m.ID).Scan(&known); err != nil {
		return err
	}
	if !known {
		if _, err := posts.Apply(ctx, a.db.Writer, o); err != nil {
			return err
		}
	}
	f, err := openMedia(a.downloadsDir, r.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	return a.saveArchiveBytes(ctx, channel, m.ID, o.Items[0].MediaID, r.SHA256, func(w io.Writer) error { _, err := io.Copy(w, f); return err })
}

func (a *App) saveArchiveBytes(ctx context.Context, channel string, messageID int, identity, expectedHash string, write func(io.Writer) error) error {
	root := filepath.Join(a.dataDir, "post-files")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, "incoming-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	if err = write(io.MultiWriter(tmp, h)); err != nil {
		return err
	}
	n, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if expectedHash != "" && expectedHash != sum {
		return fmt.Errorf("archiving changed file for message %d", messageID)
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	path := filepath.Join(root, sum)
	if _, err = os.Stat(path); os.IsNotExist(err) {
		if err = os.Rename(tmp.Name(), path); err != nil {
			if _, e := os.Stat(path); e != nil {
				return err
			}
		}
	} else if err != nil {
		return err
	}
	tx, err := a.db.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO archive_files(sha256,byte_size) VALUES(?,?)", sum, n); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE archive_items SET file_sha256=? WHERE message_id=? AND media_id=? AND file_sha256 IS NULL AND snapshot_id IN (SELECT s.id FROM archive_snapshots s JOIN archive_posts p ON p.id=s.post_id WHERE p.channel_id=?)`, sum, messageID, identity, channel); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM archive_pending_media WHERE channel_id=? AND message_id=? AND media_id=?", channel, messageID, identity); err != nil {
		return err
	}
	return tx.Commit()
}
