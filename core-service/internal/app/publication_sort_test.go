package app

import (
	"context"
	"encoding/json"
	"github.com/botnick/telegram-media-downloader/core-service/internal/posts"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPostsSortByPublicationNotImportOrEdit(t *testing.T) {
	ctx := context.Background()
	a, err := newConfiguredTestApp(ctx, Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	put := func(id int, date, edit int64) {
		t.Helper()
		_, err := posts.Apply(ctx, a.db.Writer, posts.Observation{Channel: "c", Kind: "message", ID: int64(id), PublishedAt: date, Date: edit, Items: []posts.Item{{MessageID: id, Caption: "text"}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	put(10, 300, 300)
	put(20, 100, 100)
	put(30, 200, 200)
	put(20, 100, 999)
	token, err := a.sessions.Create(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	list := func(order string, offset int) []postSummary {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/posts?channel=c&order="+order, nil)
		if offset > 0 {
			r = httptest.NewRequest("GET", "/api/posts?channel=c&order="+order+"&offset=1", nil)
		}
		r.AddCookie(&http.Cookie{Name: a.sessions.CookieName(), Value: token})
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		var result []postSummary
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 {
			t.Fatalf("response %d %s", w.Code, w.Body.String())
		}
		return result
	}
	newest := list("newest", 0)
	oldest := list("oldest", 0)
	if len(newest) != 3 || newest[0].Date != 300 || newest[2].Date != 100 {
		t.Fatalf("newest %+v", newest)
	}
	if len(oldest) != 3 || oldest[0].Date != 100 || oldest[2].Date != 300 {
		t.Fatalf("oldest %+v", oldest)
	}
	page := list("oldest", 1)
	if len(page) != 2 || page[0].Date != 200 {
		t.Fatalf("offset %+v", page)
	}
}
