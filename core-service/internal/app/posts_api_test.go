package app

import (
	"context"
	"encoding/json"
	"github.com/botnick/telegram-media-downloader/core-service/internal/telegram"
	"github.com/gotd/td/tg"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestPostArchiveKeepsOriginalBytesAfterEditAndRestart(t *testing.T) {
	ctx := context.Background()
	cfg := Config{DataDir: t.TempDir()}
	a, err := newConfiguredTestApp(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { a.Close() }()
	media := func(id int64) *tg.Message {
		return &tg.Message{ID: 7, PeerID: &tg.PeerChannel{ChannelID: 321}, Date: 2, EditDate: int(id), Message: strconv.FormatInt(id, 10), Media: &tg.MessageMediaDocument{Document: &tg.Document{ID: id, Size: 3, DCID: 2, AccessHash: 1, FileReference: []byte("ref"), Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "clip.mp4"}, &tg.DocumentAttributeVideo{}}}}}
	}
	for _, id := range []int64{101, 102} {
		m := media(id)
		if _, err := a.IngestTelegram(ctx, m, "Studio", mediaTransport(func(_ context.Context, _ telegram.Attachment, w io.Writer) error {
			_, err := io.WriteString(w, m.Message)
			return err
		})); err != nil {
			t.Fatal(err)
		}
	}
	a.Close()
	a, err = newConfiguredTestApp(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	token, err := a.sessions.Create(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, authorized bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if authorized {
			r.AddCookie(&http.Cookie{Name: a.sessions.CookieName(), Value: token})
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	list := get("/api/posts?channel=-1000000000321", true)
	var summaries []postSummary
	if err = json.Unmarshal(list.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 {
		t.Fatalf("list %d %s", list.Code, list.Body)
	}
	url := "/api/posts/" + strconv.FormatInt(summaries[0].ID, 10)
	var doc struct {
		Versions []postVersion
		Items    []postItem
	}
	res := get(url, true)
	if err = json.Unmarshal(res.Body.Bytes(), &doc); err != nil || len(doc.Versions) != 2 {
		t.Fatalf("card %s", res.Body)
	}
	for _, v := range doc.Versions {
		r := get(url+"?version="+strconv.FormatInt(v.ID, 10), true)
		if err = json.Unmarshal(r.Body.Bytes(), &doc); err != nil || len(doc.Items) != 1 {
			t.Fatalf("version %s", r.Body)
		}
		i := doc.Items[0]
		path := "/api/post-files/" + i.Hash
		if w := get(path, false); w.Code == 200 {
			t.Fatal("anonymous archive media")
		}
		if w := get(path, true); w.Code != 200 || strings.TrimSpace(w.Body.String()) != i.Caption {
			t.Fatalf("archive media status=%d got %q want %q", w.Code, w.Body.String(), i.Caption)
		}
	}
}
