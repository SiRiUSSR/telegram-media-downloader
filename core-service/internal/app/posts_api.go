package app

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/botnick/telegram-media-downloader/core-service/internal/posts"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

type postSummary struct {
	ID                   int64
	Caption              string
	Photos, Videos       int
	Preview, PreviewKind string
	Date                 int64
}
type postVersion struct {
	ID, Date int64
	Current  bool
}
type postItem struct {
	MessageID           int
	Caption, Kind, Hash string
}

func registerPostRoutes(mux *http.ServeMux, a *App) {
	bind := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, a.requireAdmin(f)) }
	bind("GET /api/posts", a.listPosts)
	bind("GET /api/post-links", a.postLinks)
	bind("GET /api/posts/{id}", a.showPost)
	bind("GET /api/post-files/{hash}", a.postFile)
	bind("GET /api/post-history", func(w http.ResponseWriter, r *http.Request) {
		on, err := posts.History(r.Context(), a.db.Reader)
		if err != nil {
			writeJSONError(w, 500, "read setting")
			return
		}
		writeJSON(w, 200, on)
	})
	bind("PUT /api/post-history", func(w http.ResponseWriter, r *http.Request) {
		var on *bool
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64)).Decode(&on) != nil || on == nil {
			writeJSONError(w, 400, "expected boolean")
			return
		}
		if err := posts.SetHistory(r.Context(), a.db.Writer, *on); err != nil {
			writeJSONError(w, 500, "save setting")
			return
		}
		writeJSON(w, 200, *on)
	})
}

func (a *App) postLinks(w http.ResponseWriter, r *http.Request) {
	ids := strings.Split(r.URL.Query().Get("ids"), ",")
	if len(ids) > 500 {
		writeJSONError(w, 400, "too many files")
		return
	}
	result := map[string]int64{}
	for _, id := range ids {
		if _, err := strconv.ParseInt(id, 10, 64); err != nil {
			continue
		}
		var post int64
		err := a.db.Reader.QueryRowContext(r.Context(), "SELECT m.post_id FROM downloads d JOIN archive_messages m ON m.channel_id=d.group_id AND m.message_id=d.message_id WHERE d.id=?", id).Scan(&post)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			writeJSONError(w, 500, "read post links")
			return
		}
		result[id] = post
	}
	writeJSON(w, 200, result)
}

func (a *App) listPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	channel := q.Get("channel")
	message := q.Get("message")
	if record := q.Get("download"); record != "" {
		err := a.db.Reader.QueryRowContext(r.Context(), "SELECT group_id,message_id FROM downloads WHERE id=?", record).Scan(&channel, &message)
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, 200, []postSummary{})
			return
		}
		if err != nil {
			writeJSONError(w, 500, "read download")
			return
		}
	}
	if channel == "" {
		writeJSONError(w, 400, "channel required")
		return
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	offset = max(0, offset)
	direction := "DESC"
	if q.Get("order") == "oldest" {
		direction = "ASC"
	}
	rows, err := a.db.Reader.QueryContext(r.Context(), `SELECT p.id,(SELECT substr(i.caption,1,180) FROM archive_items i WHERE i.snapshot_id=s.id AND i.caption<>'' ORDER BY message_id LIMIT 1),
 sum(i.media_kind='photo'),sum(i.media_kind='video'),
 coalesce((SELECT file_sha256 FROM archive_items WHERE snapshot_id=s.id AND file_sha256 IS NOT NULL ORDER BY media_kind='photo' DESC,message_id LIMIT 1),''),
 coalesce((SELECT media_kind FROM archive_items WHERE snapshot_id=s.id AND file_sha256 IS NOT NULL ORDER BY media_kind='photo' DESC,message_id LIMIT 1),''),coalesce(MIN(pub.published_at),0)
 FROM archive_posts p JOIN archive_snapshots s ON s.post_id=p.id AND s.is_current=1 JOIN archive_items i ON i.snapshot_id=s.id LEFT JOIN (SELECT m.post_id,MIN(d.published_at) published_at FROM archive_messages m JOIN telegram_publication_dates d ON d.channel_id=m.channel_id AND d.message_id=m.message_id GROUP BY m.post_id) pub ON pub.post_id=p.id WHERE p.channel_id=? AND (?='' OR EXISTS (SELECT 1 FROM archive_messages m WHERE m.post_id=p.id AND m.message_id=?)) GROUP BY p.id ORDER BY MIN(pub.published_at) IS NULL,MIN(pub.published_at) `+direction+`,p.id `+direction+` LIMIT 50 OFFSET ?`, channel, message, message, offset)
	if err != nil {
		writeJSONError(w, 500, "list posts")
		return
	}
	defer rows.Close()
	list := []postSummary{}
	for rows.Next() {
		var p postSummary
		var c sql.NullString
		if err = rows.Scan(&p.ID, &c, &p.Photos, &p.Videos, &p.Preview, &p.PreviewKind, &p.Date); err != nil {
			writeJSONError(w, 500, "read post")
			return
		}
		p.Caption = c.String
		list = append(list, p)
	}
	if rows.Err() != nil {
		writeJSONError(w, 500, "read posts")
		return
	}
	writeJSON(w, 200, list)
}

func (a *App) showPost(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q := r.URL.Query()
	ctx := r.Context()
	tx, err := a.db.Reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		writeJSONError(w, 500, "read archive")
		return
	}
	defer tx.Rollback()
	var published int64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MIN(d.published_at),0) FROM archive_messages m JOIN telegram_publication_dates d ON d.channel_id=m.channel_id AND d.message_id=m.message_id WHERE m.post_id=?", id).Scan(&published); err != nil {
		writeJSONError(w, 500, "read publication date")
		return
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,observed_at,is_current FROM archive_snapshots WHERE post_id=? ORDER BY id DESC", id)
	if err != nil {
		writeJSONError(w, 500, "read versions")
		return
	}
	versions := []postVersion{}
	var selected int64
	for rows.Next() {
		var v postVersion
		if err = rows.Scan(&v.ID, &v.Date, &v.Current); err != nil {
			rows.Close()
			writeJSONError(w, 500, "read version")
			return
		}
		versions = append(versions, v)
		if (q.Get("version") == "" && v.Current) || q.Get("version") == strconv.FormatInt(v.ID, 10) {
			selected = v.ID
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		writeJSONError(w, 500, "read versions")
		return
	}
	if selected == 0 {
		writeJSONError(w, 404, "post or version not found")
		return
	}
	items := []postItem{}
	rows, err = tx.QueryContext(ctx, "SELECT message_id,caption,media_kind,coalesce(file_sha256,'') FROM archive_items WHERE snapshot_id=? ORDER BY message_id", selected)
	if err != nil {
		writeJSONError(w, 500, "read items")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var i postItem
		if rows.Scan(&i.MessageID, &i.Caption, &i.Kind, &i.Hash) != nil {
			writeJSONError(w, 500, "read item")
			return
		}
		items = append(items, i)
	}
	if rows.Err() != nil {
		writeJSONError(w, 500, "read items")
		return
	}
	writeJSON(w, 200, map[string]any{"versions": versions, "items": items, "selected": selected, "publishedAt": published})
}

func (a *App) postFile(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if b, err := hex.DecodeString(hash); err != nil || len(b) != 32 {
		http.NotFound(w, r)
		return
	}
	var kind string
	err := a.db.Reader.QueryRowContext(r.Context(), "SELECT media_kind FROM archive_items WHERE file_sha256=? LIMIT 1", hash).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeJSONError(w, 500, "read media")
		return
	}
	f, err := openMedia(filepath.Join(a.dataDir, "post-files"), hash)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeJSONError(w, 500, "read media")
		return
	}
	// Disallow active document content when an attachment URL is opened directly.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, hash, info.ModTime(), f)
}
