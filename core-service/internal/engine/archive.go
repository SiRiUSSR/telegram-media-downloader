package engine

import (
	"context"
	"github.com/botnick/telegram-media-downloader/core-service/internal/telegram"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"time"
)

func QueueArchive(ctx context.Context, db queueWriter, account, channel string, m *tg.Message) error {
	media, err := telegram.MessageAttachment(m)
	if err != nil || (media.Type != "photo" && media.Type != "video") {
		return nil
	}
	var buf bin.Buffer
	if err = m.Encode(&buf); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO archive_pending_media(channel_id,message_id,media_id,account_id,body,retry_at) VALUES(?,?,?,?,?,?)
 ON CONFLICT(channel_id,message_id,media_id) DO UPDATE SET account_id=excluded.account_id,body=excluded.body`, channel, m.ID, media.Identity.Key(), account, buf.Buf, time.Now().Add(2*time.Minute).Unix())
	return err
}
