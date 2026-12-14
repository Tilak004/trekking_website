package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

// today returns the current date in India. Trek dates are Indian calendar days, so a trek on the 13th
// counts as past from midnight Indian time. SQL compares with date('now', '+330 minutes') to match.
func today() string { return time.Now().In(istZone).Format("2006-01-02") }

func (a *App) adminSetBookingStatus(w http.ResponseWriter, r *http.Request) {
	status := r.FormValue("status")
	back := safeNext(r.FormValue("back"))
	if back == "/" {
		back = "/admin/registrations"
	}
	sep := "?"
	if strings.Contains(back, "?") {
		sep = "&"
	}
	list, err := a.queryBookings(`WHERE k.id = ?`, pathID(r))
	if err != nil {
		a.serverError(w, err)
		return
	}
	if len(list) == 0 || !slices.Contains(nextActions(list[0].Status), status) {
		http.Error(w, "That status change isn't allowed.", http.StatusBadRequest)
		return
	}
	k := list[0]
	if status == StatusApproved {
		batch, err := a.batchByID(k.BatchID)
		if err != nil {
			a.serverError(w, err)
			return
		}
		if k.People > batch.Left() {
			redirect(w, r, "%s%serr=full", back, sep)
			return
		}
	}
	// A booking the admin approves by hand has no seat-hold timer (see holds.go).
	if _, err := a.db.Exec(`UPDATE bookings SET status = ?, hold_until = '' WHERE id = ?`, status, k.ID); err != nil {
		a.serverError(w, err)
		return
	}
	if status == StatusApproved && r.FormValue("send_pay") == "1" {
		redirect(w, r, "/admin/bookings/%d/payreq", k.ID)
		return
	}
	redirect(w, r, "%s%smsg=status", back, sep)
}

// ---- treks ----

func (a *App) adminTreks(w http.ResponseWriter, r *http.Request) {
	treks, err := a.listTreks(false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	pending, err := a.pendingBatches()
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.render(w, r, "admin_treks.html", map[string]any{"Treks": treks, "Pending": pending})
}

func (a *App) adminTrekForm(w http.ResponseWriter, r *http.Request) {
	t := Trek{Active: true, Difficulty: "Moderate",
		PickupPoints: defaultPickups}
	var batches []Batch
	if id := pathID(r); id != 0 {
		var err error
		t, err = a.trekWhere(`t.id = ?`, id)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			a.serverError(w, err)
			return
		}
		if batches, err = a.batchesForTrek(id, false); err != nil {
			a.serverError(w, err)
			return
		}
	} else if r.PathValue("id") != "" {
		http.NotFound(w, r)
		return
	} else {
		// A new trek starts with the common text from Trek defaults.
		d := a.trekDefaults()
		t.Exclusions, t.ThingsToCarry, t.FAQs = d.Exclusions, d.ThingsToCarry, d.FAQs
	}
	a.renderTrekForm(w, r, t, batches, "")
}

func (a *App) renderTrekForm(w http.ResponseWriter, r *http.Request, t Trek, batches []Batch, errMsg string) {
	leads, err := a.listLeads(true)
	if err != nil {
		a.serverError(w, err)
		return
	}
	data := map[string]any{"Trek": t, "Batches": batches, "Leads": leads, "Today": today(), "Photos": a.listPhotos(""), "TrekPhotos": a.listPhotos("treks/" + t.Slug), "Defaults": a.trekDefaults(), "Library": trekLibrary, "WhatsAppGroup": a.trekGroup(t.ID), "RevealField": opensAtField(t.RevealAt),
		"Difficulties": []string{"Easy", "Easy–Moderate", "Moderate", "Difficult", "Very Difficult"}}
	if errMsg != "" {
		data["Err"] = errMsg
	}
	a.render(w, r, "admin_trek_form.html", data)
}

func (a *App) adminSaveTrek(w http.ResponseWriter, r *http.Request) {
	t := Trek{
		ID:            pathID(r),
		Name:          trimTo(r.FormValue("name"), 120),
		Slug:          slugify(r.FormValue("slug")),
		Region:        trimTo(r.FormValue("region"), 120),
		Duration:      trimTo(r.FormValue("duration"), 60),
		DistanceKm:    formInt(r, "distance_km"),
		MaxAltitude:   formInt(r, "max_altitude"),
		Difficulty:    trimTo(r.FormValue("difficulty"), 40),
		Price:         formInt(r, "price"),
		OriginalPrice: formInt(r, "original_price"),
		Summary:       trimTo(r.FormValue("summary"), 300),
		Description:   trimTo(r.FormValue("description"), 10000),
		PickupPoints:  strings.Join(splitLines(r.FormValue("pickup_points")), "\n"),
		Photo:         r.FormValue("photo"),
		BestSeason:    trimTo(r.FormValue("best_season"), 80),
		Itinerary:     trimTo(r.FormValue("itinerary"), 10000),
		Inclusions:    strings.Join(splitLines(r.FormValue("inclusions")), "\n"),
		Exclusions:    strings.Join(splitLines(r.FormValue("exclusions")), "\n"),
		ThingsToCarry: strings.Join(splitLines(r.FormValue("things_to_carry")), "\n"),
		FAQs:          trimTo(r.FormValue("faqs"), 10000),
		Lat:           formFloat(r, "lat"),
		Lng:           formFloat(r, "lng"),
		Tags:          strings.Join(splitTags(r.FormValue("tags")), ", "),
		Elevation:     trimTo(r.FormValue("elevation"), 5000),
		Active:        r.FormValue("active") == "on",
	}
	if t.Photo != "" && !slices.Contains(a.listPhotos(""), t.Photo) {
		t.Photo = ""
	}
	if t.Slug == "" {
		t.Slug = slugify(t.Name)
	}
	// A "was" price only makes sense above the real price; otherwise show none.
	if t.OriginalPrice <= t.Price {
		t.OriginalPrice = 0
	}
	if t.Active && t.Price <= 0 {
		a.renderTrekForm(w, r, t, nil, "Set the price per person before making the trek visible to trekkers.")
		return
	}
	if t.Name == "" || t.Slug == "" || t.Price < 0 {
		a.renderTrekForm(w, r, t, nil, "Name is required and price can't be negative.")
		return
	}
	args := []any{t.Slug, t.Name, t.Region, t.Duration, t.DistanceKm, t.MaxAltitude, t.Difficulty, t.Price,
		t.Summary, t.Description, t.PickupPoints, t.Photo, t.Active,
		t.BestSeason, t.Itinerary, t.Inclusions, t.Exclusions, t.ThingsToCarry, t.FAQs, t.Lat, t.Lng, t.Tags, t.Elevation, t.OriginalPrice}
	var err error
	if t.ID == 0 {
		var res sql.Result
		res, err = a.db.Exec(`INSERT INTO treks (slug, name, region, duration, distance_km, max_altitude, difficulty, price,
summary, description, pickup_points, photo, active, best_season, itinerary, inclusions, exclusions, things_to_carry, faqs, lat, lng, tags, elevation, original_price)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
		if err == nil {
			t.ID, _ = res.LastInsertId()
		}
	} else {
		_, err = a.db.Exec(`UPDATE treks SET slug = ?, name = ?, region = ?, duration = ?, distance_km = ?, max_altitude = ?,
difficulty = ?, price = ?, summary = ?, description = ?, pickup_points = ?, photo = ?, active = ?,
best_season = ?, itinerary = ?, inclusions = ?, exclusions = ?, things_to_carry = ?, faqs = ?,
lat = ?, lng = ?, tags = ?, elevation = ?, original_price = ? WHERE id = ?`, append(args, t.ID)...)
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			batches, _ := a.batchesForTrek(t.ID, false)
			a.renderTrekForm(w, r, t, batches, "Another trek already uses this URL slug. Pick a different one.")
			return
		}
		a.serverError(w, err)
		return
	}
	if err := a.saveTrekGroup(t.ID, r); err != nil {
		redirect(w, r, "/admin/treks/%d?err=bad_group_link", t.ID)
		return
	}
	if err := a.saveTrekReveal(t.ID, strings.TrimSpace(r.FormValue("reveal_at"))); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/treks/%d?msg=saved", t.ID)
}

func (a *App) adminAddBatch(w http.ResponseWriter, r *http.Request) {
	trekID := pathID(r)
	date := r.FormValue("start_date")
	seats := formInt(r, "seats")
	if _, err := time.Parse("2006-01-02", date); err != nil || seats < 1 {
		http.Error(w, "Please give a valid date and at least 1 seat.", http.StatusBadRequest)
		return
	}
	opensAt, ok := opensAtFromForm(strings.TrimSpace(r.FormValue("opens_at")))
	if !ok {
		http.Error(w, "Please set the date and time bookings open.", http.StatusBadRequest)
		return
	}
	// New dates start as drafts; publish them from the event page.
	res, err := a.db.Exec(`INSERT INTO batches (trek_id, lead_id, start_date, seats, status, opens_at) VALUES (?, ?, ?, ?, 'draft', ?)`,
		trekID, nullID(formInt(r, "lead_id")), date, seats, opensAt)
	if err != nil {
		a.serverError(w, err)
		return
	}
	id, _ := res.LastInsertId()
	redirect(w, r, "/admin/events/%d?msg=event_created", id)
}

func (a *App) adminSetBatchLead(w http.ResponseWriter, r *http.Request) {
	b, err := a.batchByID(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	seats := formInt(r, "seats")
	if seats < b.Taken || seats < 1 {
		seats = b.Seats
	}
	if _, err := a.db.Exec(`UPDATE batches SET lead_id = ?, seats = ? WHERE id = ?`,
		nullID(formInt(r, "lead_id")), seats, b.ID); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/treks/%d?msg=batch_updated", b.TrekID)
}

func (a *App) adminDeleteBatch(w http.ResponseWriter, r *http.Request) {
	b, err := a.batchByID(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if b.Bookings > 0 {
		redirect(w, r, "/admin/treks/%d?err=batch_has_bookings", b.TrekID)
		return
	}
	if _, err := a.db.Exec(`DELETE FROM batches WHERE id = ?`, b.ID); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/treks/%d?msg=batch_deleted", b.TrekID)
}

// adminDeleteTrek deletes a trek and its dates. Treks with any bookings can't be
// deleted (that would lose booking and payment records); hide them instead.
func (a *App) adminDeleteTrek(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var bookings int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM bookings k JOIN batches b ON b.id = k.batch_id WHERE b.trek_id = ?`, id).Scan(&bookings); err != nil {
		a.serverError(w, err)
		return
	}
	if bookings > 0 {
		redirect(w, r, "/admin/treks/%d?err=trek_has_bookings", id)
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		a.serverError(w, err)
		return
	}
	defer tx.Rollback()
	for _, q := range []string{
		`UPDATE enquiries SET trek_id = NULL WHERE trek_id = ?`,
		`DELETE FROM batches WHERE trek_id = ?`,
		`DELETE FROM treks WHERE id = ?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			a.serverError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/treks?msg=trek_deleted")
}

func nullID(id int) any {
	if id <= 0 {
		return nil
	}
	return id
}

// ---- leads ----

func (a *App) adminLeads(w http.ResponseWriter, r *http.Request) {
	leads, err := a.listLeads(false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	batches, err := a.assignableBatches()
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.render(w, r, "admin_leads.html", map[string]any{"Leads": leads, "Batches": batches})
}

func (a *App) adminLeadForm(w http.ResponseWriter, r *http.Request) {
	l := Lead{Active: true}
	if id := pathID(r); id != 0 {
		var err error
		l, err = a.leadWhere(`l.id = ?`, id)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			a.serverError(w, err)
			return
		}
	} else if r.PathValue("id") != "" {
		http.NotFound(w, r)
		return
	}
	a.render(w, r, "admin_lead_form.html", map[string]any{"Lead": l, "Photos": a.listPhotos("")})
}

func (a *App) adminSaveLead(w http.ResponseWriter, r *http.Request) {
	l := Lead{
		ID:             pathID(r),
		Name:           trimTo(r.FormValue("name"), 100),
		Slug:           slugify(r.FormValue("slug")),
		Headline:       trimTo(r.FormValue("headline"), 150),
		Bio:            trimTo(r.FormValue("bio"), 5000),
		Achievements:   strings.Join(splitLines(r.FormValue("achievements")), "\n"),
		Phone:          trimTo(r.FormValue("phone"), 30),
		Photo:          r.FormValue("photo"),
		Active:         r.FormValue("active") == "on",
		City:           trimTo(r.FormValue("city"), 80),
		Certifications: strings.Join(splitLines(r.FormValue("certifications")), "\n"),
		Verified:       r.FormValue("verified") == "on",
	}
	if l.Slug == "" {
		l.Slug = slugify(l.Name)
	}
	if l.Photo != "" && !slices.Contains(a.listPhotos(""), l.Photo) {
		l.Photo = ""
	}
	fail := func(msg string) {
		a.render(w, r, "admin_lead_form.html", map[string]any{"Lead": l, "Err": msg, "Photos": a.listPhotos("")})
	}
	if l.Name == "" || l.Slug == "" {
		fail("Name is required.")
		return
	}
	args := []any{l.Slug, l.Name, l.Headline, l.Bio, l.Achievements, l.Phone, l.Photo, l.Active, l.City, l.Certifications, l.Verified}
	var err error
	if l.ID == 0 {
		var res sql.Result
		res, err = a.db.Exec(`INSERT INTO leads (slug, name, headline, bio, achievements, phone, photo, active, city, certifications, verified)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
		if err == nil {
			l.ID, _ = res.LastInsertId()
		}
	} else {
		_, err = a.db.Exec(`UPDATE leads SET slug = ?, name = ?, headline = ?, bio = ?, achievements = ?, phone = ?, photo = ?, active = ?,
city = ?, certifications = ?, verified = ? WHERE id = ?`,
			append(args, l.ID)...)
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			fail("Another lead already uses this URL slug. Pick a different one.")
			return
		}
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/leads/%d?msg=saved", l.ID)
}

// ---- users ----

// Customer is one row of the admin Customers page: a trekker's account, with
// what they have booked. Guests booked with just a name and phone; the site
// made them a placeholder account (see guestUser).
type Customer struct {
	User
	Guest     bool
	Confirmed int     // bookings approved or done (not waiting, cancelled or rejected)
	Duplicate []DupRef // other accounts with the same phone number
}

type DupRef struct {
	ID    int64
	Name  string
	Guest bool
}

var customerTabs = []struct {
	Key, Label string
	Count      int
}{
	{"all", "All", 0},
	{"signedup", "Signed up", 0},
	{"guests", "Guests", 0},
	{"never", "Never booked", 0},
	{"repeat", "Repeat trekkers", 0},
	{"duplicates", "Possible duplicates", 0},
}

func (c Customer) in(tab string) bool {
	switch tab {
	case "signedup":
		return !c.Guest
	case "guests":
		return c.Guest
	case "never":
		return c.Bookings == 0
	case "repeat":
		return c.Confirmed >= 2
	case "duplicates":
		return len(c.Duplicate) > 0
	}
	return true
}

func digitsOf(s string) string {
	return strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, s)
}

// phoneKey reduces a phone number to its last 10 digits, so "+91 98450 12345"
// and "098450-12345" match.
func phoneKey(p string) string {
	d := digitsOf(p)
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	if len(d) < 10 {
		return ""
	}
	return d
}

// adminUsers lists customers. ?show= picks a tab and ?q= searches name, phone
// and email. Read-only: it never changes or merges accounts.
func (a *App) adminUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`SELECT u.id, u.name, u.email, u.phone, u.created_at,
(SELECT COUNT(*) FROM bookings k WHERE k.user_id = u.id),
(SELECT COUNT(*) FROM bookings k WHERE k.user_id = u.id AND k.status IN (` + confirmedStatuses + `))
FROM users u WHERE u.is_admin = 0 ORDER BY u.id DESC LIMIT 5000`)
	if err != nil {
		a.serverError(w, err)
		return
	}
	defer rows.Close()
	var all []Customer
	byPhone := map[string][]int{} // phone → positions in all
	for rows.Next() {
		var c Customer
		if err := rows.Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.CreatedAt, &c.Bookings, &c.Confirmed); err != nil {
			a.serverError(w, err)
			return
		}
		c.Guest = strings.HasPrefix(c.Email, "guest-")
		if c.Guest {
			c.Email = "" // placeholder address, not a real one
		}
		if k := phoneKey(c.Phone); k != "" {
			byPhone[k] = append(byPhone[k], len(all))
		}
		all = append(all, c)
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, err)
		return
	}
	for i := range all {
		for _, j := range byPhone[phoneKey(all[i].Phone)] {
			if j != i {
				all[i].Duplicate = append(all[i].Duplicate, DupRef{all[j].ID, all[j].Name, all[j].Guest})
			}
		}
	}

	// Search: name or email contains the text, or the phone contains the digits
	// typed (ignoring spaces and a +91 / 0 prefix, so "98450 12345" works).
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	qDigits := digitsOf(q)
	if k := phoneKey(q); k != "" {
		qDigits = k
	}
	matches := func(c Customer) bool {
		if q == "" || strings.Contains(strings.ToLower(c.Name), q) || strings.Contains(strings.ToLower(c.Email), q) {
			return true
		}
		return len(qDigits) >= 3 && strings.Contains(digitsOf(c.Phone), qDigits)
	}

	tab := r.URL.Query().Get("show")
	tabs := slices.Clone(customerTabs)
	found := false
	for _, t := range tabs {
		found = found || t.Key == tab
	}
	if !found {
		tab = "all"
	}
	var list []Customer
	for _, c := range all {
		if !matches(c) {
			continue
		}
		for i := range tabs {
			if c.in(tabs[i].Key) {
				tabs[i].Count++
			}
		}
		if c.in(tab) {
			list = append(list, c)
		}
	}
	// Duplicates sit next to each other, so the pair is easy to compare.
	if tab == "duplicates" {
		slices.SortStableFunc(list, func(x, y Customer) int { return strings.Compare(phoneKey(x.Phone), phoneKey(y.Phone)) })
	}
	a.render(w, r, "admin_users.html", map[string]any{"Users": list, "Tab": tab, "Tabs": tabs, "Q": r.URL.Query().Get("q")})
}

// adminMergeCustomer moves every booking of a guest account ({id}) into another
// account with the same phone number (form value "into"), then removes the
// now-empty guest account. Only an admin can do it, one pair at a time, after
// checking it is the same person: phone numbers aren't verified, so the site
// never does this by itself. Nothing is deleted except the empty guest login;
// the log line records the moved bookings so the merge could be undone.
func (a *App) adminMergeCustomer(w http.ResponseWriter, r *http.Request) {
	from, into := pathID(r), int64(formInt(r, "into"))
	type acct struct {
		name, email, phone string
		admin, lead        bool
	}
	load := func(id int64) (acct, error) {
		var c acct
		err := a.db.QueryRow(`SELECT u.name, u.email, u.phone, u.is_admin, EXISTS (SELECT 1 FROM leads l WHERE l.user_id = u.id)
FROM users u WHERE u.id = ?`, id).Scan(&c.name, &c.email, &c.phone, &c.admin, &c.lead)
		return c, err
	}
	src, err1 := load(from)
	dst, err2 := load(into)
	if err1 != nil || err2 != nil || from == into || src.admin || dst.admin || src.lead ||
		!strings.HasPrefix(src.email, "guest-") || phoneKey(src.phone) == "" || phoneKey(src.phone) != phoneKey(dst.phone) {
		redirect(w, r, "/admin/users?show=duplicates&err=cannot_merge")
		return
	}

	tx, err := a.db.Begin()
	if err != nil {
		a.serverError(w, err)
		return
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id FROM bookings WHERE user_id = ? ORDER BY id`, from)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var moved []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			a.serverError(w, err)
			return
		}
		moved = append(moved, fmt.Sprint(id))
	}
	rows.Close()
	if _, err := tx.Exec(`UPDATE bookings SET user_id = ? WHERE user_id = ?`, into, from); err != nil {
		a.serverError(w, err)
		return
	}
	// Sessions go with the account (ON DELETE CASCADE). With foreign keys on, this
	// fails, and the whole merge is rolled back, if anything still points at it.
	if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, from); err != nil {
		a.serverError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, err)
		return
	}
	log.Printf("customers merged by admin %d: guest user %d (%q, %s, %s) into user %d (%q); bookings moved: [%s]",
		currentUser(r).ID, from, src.name, src.phone, src.email, into, dst.name, strings.Join(moved, ", "))
	redirect(w, r, "/admin/users?show=duplicates&msg=customers_merged")
}
