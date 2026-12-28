package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDriveFolderID(t *testing.T) {
	id := "1AbCdEfGhIjKlMnOpQrStUvWxYz_-0123"
	for _, in := range []string{
		id,
		"https://drive.google.com/drive/folders/" + id,
		"https://drive.google.com/drive/folders/" + id + "?usp=sharing",
		"https://drive.google.com/drive/u/0/folders/" + id,
		"https://drive.google.com/open?id=" + id,
		"  https://drive.google.com/drive/folders/" + id + "  ",
	} {
		if got, ok := driveFolderID(in); !ok || got != id {
			t.Errorf("driveFolderID(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "short", "https://example.com/drive/folders/" + id, "https://drive.google.com/file/d/" + id + "/view", "a b c d e f g h i j k"} {
		if got, ok := driveFolderID(in); ok {
			t.Errorf("driveFolderID(%q) accepted as %q", in, got)
		}
	}
}

func TestFetchDriveFolder(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		w.Write([]byte(`{"files":[{"id":"IMG1234567890","name":"a.jpg","mimeType":"image/jpeg"},{"id":"VID1234567890","name":"b.mp4","mimeType":"video/mp4"}]}`))
	}))
	old := driveAPI
	driveAPI = srv.URL
	defer func() { driveAPI = old }()

	t.Setenv("GOOGLE_DRIVE_API_KEY", "")
	if _, err := fetchDriveFolder("FOLDER1234567890"); err == nil {
		t.Fatal("expected an error without an API key")
	}

	t.Setenv("GOOGLE_DRIVE_API_KEY", "SECRETKEY123")
	items, err := fetchDriveFolder("FOLDER1234567890")
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%v err=%v", items, err)
	}
	if !strings.Contains(gotQuery, "'FOLDER1234567890' in parents") {
		t.Errorf("query = %q", gotQuery)
	}
	if items[0].Video || !items[1].Video || items[1].Embed != "https://drive.google.com/file/d/VID1234567890/preview" {
		t.Errorf("items = %+v", items)
	}
	if p, v := countMedia(items); p != 1 || v != 1 {
		t.Errorf("countMedia = %d, %d", p, v)
	}

	// An unreachable Drive must not leak the API key through the error text.
	srv.Close()
	if _, err := fetchDriveFolder("FOLDER1234567890"); err == nil || strings.Contains(err.Error(), "SECRETKEY123") {
		t.Errorf("error should exist and not contain the key: %v", err)
	}
}

// The public Completed treks pages, end to end against a fake Drive.
func TestCompletedPages(t *testing.T) {
	drive := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"files":[{"id":"IMG1234567890","name":"a.jpg","mimeType":"image/jpeg"},{"id":"VID1234567890","name":"b.mp4","mimeType":"video/mp4"}]}`))
	}))
	defer drive.Close()
	old := driveAPI
	driveAPI = drive.URL
	defer func() { driveAPI = old }()
	t.Setenv("GOOGLE_DRIVE_API_KEY", "k")

	db, err := openDB(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, photosDir: t.TempDir()}
	// Trek 1: visible, past live event with a folder. Trek 2: past event without a folder.
	// Trek 3: a future event with a folder. Trek 4: past event, folder, but the trek is hidden.
	db.Exec(`INSERT INTO treks (id, slug, name, region, photo, active) VALUES (101,'t-one','One Betta','Karnataka','treks/one/c.jpg',1),(102,'t-two','Two','X','',1),(103,'t-three','Three','X','',1),(104,'t-four','Four','X','',0)`)
	db.Exec(`INSERT INTO batches (id, trek_id, start_date, seats, status) VALUES (11,101,'2020-01-01',10,'live'),(12,102,'2020-01-01',10,'live'),(13,103,'2999-01-01',10,'live'),(14,104,'2020-01-01',10,'live')`)
	for _, id := range []int{11, 13, 14} {
		db.Exec(`INSERT INTO event_albums (batch_id, folder_id) VALUES (?, 'FOLDER1234567890')`, id)
	}

	get := func(h http.HandlerFunc, path, id string) (int, string) {
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec.Code, rec.Body.String()
	}
	code, body := get(a.galleryCompleted, "/completed-treks", "")
	if code != 200 || !strings.Contains(body, "One Betta") || strings.Contains(body, "Three") || strings.Contains(body, "Four") || strings.Contains(body, `"Two"`) {
		t.Fatalf("list: %d %s", code, body)
	}
	if !strings.Contains(body, `"Photos":1`) || !strings.Contains(body, `"Videos":1`) {
		t.Errorf("counts missing: %s", body)
	}
	code, body = get(a.galleryAlbum, "/completed-treks/11", "11")
	if code != 200 || !strings.Contains(body, "VID1234567890/preview") {
		t.Fatalf("album: %d %s", code, body)
	}
	for _, id := range []string{"12", "13", "14", "99", "x"} {
		if code, _ := get(a.galleryAlbum, "/completed-treks/"+id, id); code != 404 {
			t.Errorf("album %s: status %d, want 404", id, code)
		}
	}
}

func TestCompletedEventForm(t *testing.T) {
	db, err := openDB(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, photosDir: t.TempDir(), adminMode: true}
	db.Exec(`INSERT INTO treks (id, slug, name, region, active) VALUES (201,'c-one','Old Betta','X',1)`)
	post := func(form string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/admin/events/new", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		a.consoleSaveEvent(rec, req)
		return rec
	}
	count := func() (n int) {
		db.QueryRow(`SELECT COUNT(*) FROM batches WHERE trek_id = 201`).Scan(&n)
		return
	}
	folder := "https://drive.google.com/drive/folders/1AbCdEfGhIjKlMnOpQrStUv"
	if post("completed=1&trek_id=201&start_date=2999-01-01&folder="); count() != 0 {
		t.Error("a future date must be refused")
	}
	if post("completed=1&trek_id=201&start_date=2020-05-05&folder=nonsense"); count() != 0 {
		t.Error("a bad folder link must be refused")
	}
	rec := post("completed=1&trek_id=201&start_date=2020-05-05&folder=" + folder)
	if rec.Code >= 400 || count() != 1 {
		t.Fatalf("status %d, events %d: %s", rec.Code, count(), rec.Body.String())
	}
	var status, f string
	db.QueryRow(`SELECT b.status, a.folder_id FROM batches b JOIN event_albums a ON a.batch_id = b.id WHERE b.trek_id = 201`).Scan(&status, &f)
	if status != "live" || f != "1AbCdEfGhIjKlMnOpQrStUv" {
		t.Errorf("status %q folder %q", status, f)
	}
}

// A trek that has already run and has nothing scheduled leaves the home page; it stays on
// Completed Treks. Treks never run, or with a date coming, stay listed.
// A trek that has run and has nothing scheduled stays on the home page as
// "Not open now", listed after the others, and never reads as "Opening soon".
func TestHomeShowsFinishedTreksAsNotOpen(t *testing.T) {
	db, err := openDB(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, photosDir: t.TempDir()}
	db.Exec(`INSERT INTO treks (id, slug, name, region, price, active) VALUES
 (301,'h-done','Finished Betta','X',999,1),(302,'h-new','Never Run Betta','X',1099,1),(303,'h-again','Again Betta','X',1199,1)`)
	db.Exec(`INSERT INTO batches (trek_id, start_date, seats, status) VALUES
 (301,'2020-01-01',10,'live'),(302,'2999-01-01',10,'draft'),(303,'2020-01-01',10,'live'),(303,'2999-01-01',10,'live')`)
	rec := httptest.NewRecorder()
	a.home(rec, httptest.NewRequest("GET", "/", nil))
	var d struct {
		FinderData []struct{ Slug, Status string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	status, order := map[string]string{}, []string{}
	for _, f := range d.FinderData {
		status[f.Slug] = f.Status
		order = append(order, f.Slug)
	}
	if status["h-done"] != PhaseNotOpen || status["h-new"] != PhaseOpeningSoon || status["h-again"] != PhaseOpen {
		t.Errorf("statuses: finished=%q never-run=%q rerun=%q", status["h-done"], status["h-new"], status["h-again"])
	}
	if len(order) == 0 || order[len(order)-1] != "h-done" {
		t.Errorf("finished trek should be listed last, got %v", order)
	}
}
