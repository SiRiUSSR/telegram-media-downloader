package posts

import (
	"github.com/botnick/telegram-media-downloader/core-service/internal/telegram"
	"github.com/gotd/td/tg"
)

func FromMessage(channel string, m *tg.Message) (Observation, bool) {
	if m == nil {
		return Observation{}, false
	}
	item := Item{MessageID: m.ID, Caption: m.Message}
	if a, err := telegram.MessageAttachment(m); err == nil && (a.Type == "photo" || a.Type == "video") {
		item.MediaKind = a.Type
		item.MediaID = a.Identity.Key()
	} else if m.Message == "" {
		return Observation{}, false
	}
	o := Observation{Channel: channel, Kind: "message", ID: int64(m.ID), Date: int64(max(m.Date, m.EditDate)), Items: []Item{item}}
	o.PublishedAt = int64(m.Date)
	if m.GroupedID != 0 {
		o.Kind = "album"
		o.ID = m.GroupedID
	}
	return o, true
}
