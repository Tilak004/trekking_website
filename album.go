package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Completed treks: a past event can have a Google Drive folder of photos and
// videos attached to it (admin → Events → the event). The public Completed Treks page then
// lists the folder's files straight from Drive, so adding a file to the folder
// is all it takes. Nothing is copied to our server: photos load from Google's
// image servers and videos play in Google's embedded player.
//
// Needs a free Google API key in GOOGLE_DRIVE_API_KEY (see deploy/DEPLOY.md),
// and the folder shared as "Anyone with the link: Viewer". The key stays on the
// server; visitors only ever see the file links.

// driveAPI is the Drive "list files" endpoint (a variable so a test can point it elsewhere).
var driveAPI = "https://www.googleapis.com/drive/v3/files"

const (
	albumTTL     = 10 * time.Minute // how long a folder listing is reused
	albumErrTTL  = time.Minute      // how long a failed listing is remembered
	albumMaxPage = 5                // pages of 1000 files; more than enough for one trek
)

func migrateAlbums(db *sql.DB) {
	db.Exec(`CREATE TABLE IF NOT EXISTS event_albums (
  batch_id  INTEGER PRIMARY KEY,
  folder_id TEXT NOT NULL
)`)
}

// DriveItem is one photo or video in an album.
type DriveItem struct {
	ID, Name    string
	Video       bool
	Thumb, Full string // image links: a small one for the grid, a large one for the viewer
	Embed       string // videos: the Google player link
}

func newDriveItem(id, name, mime string) DriveItem {
	thumb := "https://drive.google.com/thumbnail?id=" + url.QueryEscape(id)
	it := DriveItem{ID: id, Name: name, Video: strings.HasPrefix(mime, "video/"), Thumb: thumb + "&sz=w640", Full: thumb + "&sz=w2000"}
	if it.Video {
		it.Embed = "https://drive.google.com/file/d/" + url.PathEscape(id) + "/preview"
	}
	return it
}

var (
	folderIDRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{10,100}$`)
	folderPathRe = regexp.MustCompile(`/folders/([A-Za-z0-9_-]{10,100})`)
)

// driveFolderID accepts a pasted Drive folder link (or the bare id) and returns the folder id.
func driveFolderID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if folderIDRe.MatchString(s) {
		return s, true
	}
	u, err := url.Parse(s)
	if err != nil || (u.Host != "drive.google.com" && u.Host != "www.drive.google.com") {
		return "", false
	}
	if m := folderPathRe.FindStringSubmatch(u.Path); m != nil {
		return m[1], true
	}
	if id := u.Query().Get("id"); folderIDRe.MatchString(id) {
		return id, true
	}
	return "", false
}

type albumEntry struct {
	items []DriveItem
	err   error
	at    time.Time
	ttl   time.Duration
}

var albumCache = struct {
	sync.Mutex
	m map[string]albumEntry
}{m: map[string]albumEntry{}}

var driveClient = &http.Client{Timeout: 10 * time.Second}

// driveFolder lists a folder's photos and videos. Results are kept for a few
// minutes; if Drive can't be reached, the last good listing is served.
func driveFolder(folder string) ([]DriveItem, error) {
	albumCache.Lock()
	e, ok := albumCache.m[folder]
	albumCache.Unlock()
	if ok && time.Since(e.at) < e.ttl {
		return e.items, e.err
	}
	items, err := fetchDriveFolder(folder)
	next := albumEntry{items: items, err: err, at: time.Now(), ttl: albumTTL}
	if err != nil {
		next.ttl = albumErrTTL
		if ok && e.err == nil {
			next.items, next.err = e.items, nil // keep showing the last good listing
		}
	}
	albumCache.Lock()
	albumCache.m[folder] = next
	albumCache.Unlock()
	return next.items, next.err
}

// forgetFolder drops a cached listing so a changed link shows up straight away.
func forgetFolder(folder string) {
	albumCache.Lock()
	delete(albumCache.m, folder)
	albumCache.Unlock()
}

func fetchDriveFolder(folder string) ([]DriveItem, error) {
	key := os.Getenv("GOOGLE_DRIVE_API_KEY")
	if key == "" {
		return nil, errors.New("the Google Drive API key isn't set up on the server yet")
	}
	var out []DriveItem
	token := ""
	for page := 0; page < albumMaxPage; page++ {
		q := url.Values{}
		q.Set("q", "'"+folder+"' in parents and trashed = false and (mimeType contains 'image/' or mimeType contains 'video/')")
		q.Set("fields", "nextPageToken,files(id,name,mimeType)")
		q.Set("orderBy", "name_natural")
		q.Set("pageSize", "1000")
		q.Set("supportsAllDrives", "true")
		q.Set("includeItemsFromAllDrives", "true")
		q.Set("key", key)
		if token != "" {
			q.Set("pageToken", token)
		}
		resp, err := driveClient.Get(driveAPI + "?" + q.Encode())
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err // the full error carries the request address, which contains the API key
			}
			return nil, fmt.Errorf("couldn't reach Google Drive: %v", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, driveError(resp.StatusCode, body)
		}
		var res struct {
			NextPageToken string `json:"nextPageToken"`
			Files         []struct{ ID, Name, MimeType string }
		}
		if err := json.Unmarshal(body, &res); err != nil {
			return nil, errors.New("Google Drive sent an answer we couldn't read")
		}
		for _, f := range res.Files {
			out = append(out, newDriveItem(f.ID, f.Name, f.MimeType))
		}
		if res.NextPageToken == "" {
			break
		}
		token = res.NextPageToken
	}
	return out, nil
}

func driveError(status int, body []byte) error {
	var e struct {
		Error struct{ Message string }
	}
	json.Unmarshal(body, &e)
	switch status {
	case http.StatusNotFound:
		return errors.New("Google Drive can't find that folder. Check the link, and that the folder is shared as \"Anyone with the link\" (Viewer)")
	case http.StatusForbidden, http.StatusBadRequest:
		msg := e.Error.Message
		if msg == "" {
			msg = http.StatusText(status)
		}
		return fmt.Errorf("Google Drive refused the request (%s). Check the API key, and that the Drive API is enabled for it", msg)
	}
	return fmt.Errorf("Google Drive answered with an error (%d)", status)
}

func countMedia(items []DriveItem) (photos, videos int) {
	for _, it := range items {
		if it.Video {
			videos++
		} else {
			photos++
		}
	}
	return
}

// ---- admin: attach a folder to an event ----

func (a *App) albumFolder(batchID int64) string {
	var f string
	a.db.QueryRow(`SELECT folder_id FROM event_albums WHERE batch_id = ?`, batchID).Scan(&f)
	return f
}

// AlbumInfo is what the event page shows about its folder.
type AlbumInfo struct {
	Link           string // the folder link to show in the box
	Photos, Videos int
	Error          string
}

func (a *App) albumInfo(batchID int64) AlbumInfo {
	f := a.albumFolder(batchID)
	if f == "" {
		return AlbumInfo{}
	}
	info := AlbumInfo{Link: "https://drive.google.com/drive/folders/" + f}
	items, err := driveFolder(f)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Photos, info.Videos = countMedia(items)
	return info
}

// consoleSetAlbum saves (or clears) the Drive folder for an event.
func (a *App) consoleSetAlbum(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if _, err := a.eventByID(id); err != nil {
		http.NotFound(w, r)
		return
	}
	raw := strings.TrimSpace(r.FormValue("folder"))
	old := a.albumFolder(id)
	if raw == "" {
		a.db.Exec(`DELETE FROM event_albums WHERE batch_id = ?`, id)
		forgetFolder(old)
		redirect(w, r, "/admin/events/%d?msg=album_removed", id)
		return
	}
	folder, ok := driveFolderID(raw)
	if !ok {
		redirect(w, r, "/admin/events/%d?err=bad_album", id)
		return
	}
	if _, err := a.db.Exec(`INSERT INTO event_albums (batch_id, folder_id) VALUES (?, ?)
ON CONFLICT(batch_id) DO UPDATE SET folder_id = excluded.folder_id`, id, folder); err != nil {
		a.serverError(w, err)
		return
	}
	forgetFolder(old)
	forgetFolder(folder)
	redirect(w, r, "/admin/events/%d?msg=album_saved", id)
}

// ---- public: Completed Treks page ----

// CompletedTrek is one card on the Completed treks tab.
type CompletedTrek struct {
	ID                 int64
	Name, Region, Date string
	Cover              string // a ready-to-use image link, empty if there is nothing to show
	Photos, Videos     int
	folder             string
}

// A completed trek is a published event whose date has passed, on a visible trek
// that has been revealed, and that has a Drive folder attached.
const completedSQL = `
SELECT b.id, t.name, t.region, b.start_date, t.photo, al.folder_id
FROM batches b JOIN treks t ON t.id = b.trek_id JOIN event_albums al ON al.batch_id = b.id
WHERE b.status = 'live' AND b.start_date < date('now', '+330 minutes') AND t.active = 1
  AND (t.reveal_at = '' OR t.reveal_at <= datetime('now'))`

func (a *App) completedTreks(where string, args ...any) ([]CompletedTrek, error) {
	rows, err := a.db.Query(completedSQL+where+` ORDER BY b.start_date DESC, b.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompletedTrek
	for rows.Next() {
		var c CompletedTrek
		var cover string
		if err := rows.Scan(&c.ID, &c.Name, &c.Region, &c.Date, &cover, &c.folder); err != nil {
			return nil, err
		}
		if cover != "" {
			c.Cover = (&url.URL{Path: "/photos/" + cover}).EscapedPath()
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (a *App) galleryCompleted(w http.ResponseWriter, r *http.Request) {
	list, err := a.completedTreks("")
	if err != nil {
		a.serverError(w, err)
		return
	}
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func(c *CompletedTrek) {
			defer wg.Done()
			items, err := driveFolder(c.folder)
			if err != nil {
				return
			}
			c.Photos, c.Videos = countMedia(items)
			if c.Cover == "" {
				for _, it := range items {
					if !it.Video {
						c.Cover = it.Thumb
						break
					}
				}
			}
		}(&list[i])
	}
	wg.Wait()
	// A folder that can't be read, or is empty, would only be a blank card.
	shown := []CompletedTrek{}
	for _, c := range list {
		if c.Photos+c.Videos > 0 {
			shown = append(shown, c)
		}
	}
	a.render(w, r, "gallery_completed.html", map[string]any{"Completed": shown})
}

func (a *App) galleryAlbum(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	list, err := a.completedTreks(` AND b.id = ?`, id)
	if err != nil {
		a.serverError(w, err)
		return
	}
	if id == 0 || len(list) == 0 {
		a.notFound(w, r)
		return
	}
	c := list[0]
	items, ferr := driveFolder(c.folder)
	if items == nil {
		items = []DriveItem{}
	}
	c.Photos, c.Videos = countMedia(items)
	a.render(w, r, "gallery_album.html", map[string]any{"Album": c, "Items": items, "Unavailable": ferr != nil && len(items) == 0})
}

// consoleSaveCompleted records a trek that already took place (for example one run before this
// website existed): a published event on a past date, with no booking window, and optionally
// its Google Drive folder. It then shows on the Completed Treks page.
func (a *App) consoleSaveCompleted(w http.ResponseWriter, r *http.Request) {
	e := Event{TrekID: int64(formInt(r, "trek_id")), StartDate: r.FormValue("start_date"),
		LeadID: int64(formInt(r, "lead_id")), Seats: 1, Status: BatchLive}
	if _, err := time.Parse("2006-01-02", e.StartDate); err != nil {
		a.renderEvent(w, r, e, "Please pick the date the trek took place.")
		return
	}
	if e.StartDate >= today() {
		a.renderEvent(w, r, e, "A completed event needs a date in the past. For a trek that is still to come, use New event.")
		return
	}
	var n int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM treks WHERE id = ?`, e.TrekID).Scan(&n); err != nil || n == 0 {
		a.renderEvent(w, r, e, "Please pick a trek from the list.")
		return
	}
	folder := ""
	if raw := strings.TrimSpace(r.FormValue("folder")); raw != "" {
		var ok bool
		if folder, ok = driveFolderID(raw); !ok {
			a.renderEvent(w, r, e, flashErrors["bad_album"])
			return
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		a.serverError(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO batches (trek_id, lead_id, start_date, seats, status, opens_at) VALUES (?, ?, ?, 1, 'live', '')`,
		e.TrekID, nullID(int(e.LeadID)), e.StartDate)
	if err != nil {
		a.serverError(w, err)
		return
	}
	id, _ := res.LastInsertId()
	if folder != "" {
		if _, err := tx.Exec(`INSERT INTO event_albums (batch_id, folder_id) VALUES (?, ?)`, id, folder); err != nil {
			a.serverError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/events/%d?msg=completed_added", id)
}

// treksAlreadyRun is the set of treks with at least one published event whose date has passed.
func (a *App) treksAlreadyRun() map[int64]bool {
	out := map[int64]bool{}
	rows, err := a.db.Query(`SELECT DISTINCT trek_id FROM batches WHERE status = 'live' AND start_date < date('now', '+330 minutes')`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}
