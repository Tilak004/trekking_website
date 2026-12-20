package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// The admin console runs as its own process ("northstar -mode admin", port 8081 by
// default) on the same database as the public site. It has its own login and
// session cookie, so nothing here is reachable from the public server.
//
// Money: payments are UPI, checked by the team and marked paid on a booking
// (see payments.go), so "collected" is the sum of paid_amount on paid bookings.
// "Booked value" is trek price x people on approved or completed bookings, and
// "to collect" is the booked value that has not been marked paid yet.

const BatchDraft = "draft" // saved by an admin but not yet published

func isConsolePage(name string) bool {
	return strings.HasPrefix(name, "admin_") || strings.HasPrefix(name, "console_")
}

const confirmedStatuses = `'approved', 'completed'`

func (a *App) adminRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticFiles())
	mux.Handle("GET /photos/", a.servePhotos())

	mux.HandleFunc("GET /login", a.adminLoginForm)
	mux.HandleFunc("POST /login", a.adminLogin)
	mux.HandleFunc("POST /logout", a.adminLogout)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { redirect(w, r, "/admin") })
	mux.HandleFunc("/", http.NotFound)

	adm := a.requireAdmin
	mux.HandleFunc("GET /admin", adm(a.consoleDashboard))

	mux.HandleFunc("GET /admin/events", adm(a.consoleEvents))
	mux.HandleFunc("GET /admin/events/new", adm(a.consoleEvent))
	mux.HandleFunc("POST /admin/events/new", adm(a.consoleSaveEvent))
	mux.HandleFunc("GET /admin/events/{id}", adm(a.consoleEvent))
	mux.HandleFunc("POST /admin/events/{id}", adm(a.consoleSaveEvent))
	mux.HandleFunc("POST /admin/events/{id}/status", adm(a.consoleEventStatus))
	mux.HandleFunc("POST /admin/events/{id}/album", adm(a.consoleSetAlbum))
	mux.HandleFunc("POST /admin/events/{id}/cancel", adm(a.consoleCancelEvent))
	mux.HandleFunc("POST /admin/events/{id}/delete", adm(a.consoleDeleteEvent))
	mux.HandleFunc("POST /admin/batches/{id}/review", adm(a.adminReviewBatch))

	mux.HandleFunc("GET /admin/registrations", adm(a.consoleRegistrations))
	mux.HandleFunc("GET /admin/registrations.csv", adm(a.consoleRegistrationsCSV))
	mux.HandleFunc("POST /admin/bookings/{id}/status", adm(a.adminSetBookingStatus))
	mux.HandleFunc("POST /admin/bookings/{id}/paid", adm(a.adminSetPaid))
	mux.HandleFunc("POST /admin/bookings/{id}/claim-reject", adm(a.adminRejectClaim))
	mux.HandleFunc("POST /admin/bookings/{id}/cancel", adm(a.adminCancelBooking))
	mux.HandleFunc("POST /admin/bookings/{id}/refunded", adm(a.adminMarkRefunded))
	mux.HandleFunc("POST /admin/bookings/{id}/confirm-sent", adm(a.adminMarkConfirmSent))
	mux.HandleFunc("GET /admin/bookings/{id}/payreq", adm(a.adminPayRequest))
	// The payment request page shows this QR; the public site serves the same image.
	mux.HandleFunc("GET /pay/{id}/{token}/qr.png", adm(a.payQR))

	mux.HandleFunc("GET /admin/analytics", adm(a.consoleAnalytics))
	mux.HandleFunc("GET /admin/enquiries", adm(a.consoleEnquiries))
	mux.HandleFunc("POST /admin/enquiries/{id}/replied", adm(a.consoleEnquiryReplied))

	mux.HandleFunc("GET /admin/treks", adm(a.adminTreks))
	mux.HandleFunc("GET /admin/treks/new", adm(a.adminTrekForm))
	mux.HandleFunc("GET /admin/trek-defaults", adm(a.adminTrekDefaults))
	mux.HandleFunc("POST /admin/trek-defaults", adm(a.adminSaveTrekDefaults))
	mux.HandleFunc("POST /admin/treks/new", adm(a.adminSaveTrek))
	mux.HandleFunc("GET /admin/treks/{id}", adm(a.adminTrekForm))
	mux.HandleFunc("POST /admin/treks/{id}", adm(a.adminSaveTrek))
	mux.HandleFunc("POST /admin/treks/{id}/batches", adm(a.adminAddBatch))
	mux.HandleFunc("POST /admin/treks/{id}/trail", adm(a.adminSetTrailStatus))
	mux.HandleFunc("POST /admin/treks/{id}/delete", adm(a.adminDeleteTrek))
	mux.HandleFunc("POST /admin/batches/{id}/lead", adm(a.adminSetBatchLead))
	mux.HandleFunc("POST /admin/batches/{id}/delete", adm(a.adminDeleteBatch))
	mux.HandleFunc("POST /admin/photos/upload", adm(a.adminUploadPhoto))
	mux.HandleFunc("POST /admin/photos/delete", adm(a.adminDeletePhoto))
	mux.HandleFunc("GET /admin/leads", adm(a.adminLeads))
	mux.HandleFunc("GET /admin/leads/new", adm(a.adminLeadForm))
	mux.HandleFunc("POST /admin/leads/new", adm(a.adminSaveLead))
	mux.HandleFunc("GET /admin/leads/{id}", adm(a.adminLeadForm))
	mux.HandleFunc("POST /admin/leads/{id}", adm(a.adminSaveLead))
	mux.HandleFunc("POST /admin/leads/{id}/status", adm(a.adminSetLeadStatus))
	mux.HandleFunc("POST /admin/leads/{id}/assign", adm(a.adminAssignLead))
	mux.HandleFunc("GET /admin/users", adm(a.adminUsers))
	mux.HandleFunc("POST /admin/users/{id}/merge", adm(a.adminMergeCustomer))
	return a.spa(a.withUser(mux))
}

// ---- login ----

func (a *App) adminLoginForm(w http.ResponseWriter, r *http.Request) {
	if u := currentUser(r); u != nil && u.IsAdmin {
		redirect(w, r, "/admin")
		return
	}
	a.render(w, r, "console_login.html", map[string]any{"Next": r.URL.Query().Get("next")})
}

func (a *App) adminLogin(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	next := r.FormValue("next")
	var id int64
	var hash string
	var isAdmin bool
	ip := clientIP(r)
	if wait, blocked := limiter.blocked(ip, email); blocked {
		a.render(w, r, "console_login.html", map[string]any{"Email": email, "Next": next, "Err": tooMany(wait), "Status": http.StatusTooManyRequests})
		return
	}
	err := a.db.QueryRow(`SELECT id, password_hash, is_admin FROM users WHERE email = ?`, email).Scan(&id, &hash, &isAdmin)
	// One message for every failure, so the form never says which part was wrong.
	if err != nil || !isAdmin || bcrypt.CompareHashAndPassword([]byte(hash), []byte(r.FormValue("password"))) != nil {
		limiter.fail(ip, email)
		log.Printf("admin login failed for %q from %s", email, ip)
		a.render(w, r, "console_login.html", map[string]any{"Email": email, "Next": next, "Err": "Wrong email or password, or this account is not an admin."})
		return
	}
	limiter.success(ip, email)
	log.Printf("admin login ok for %q from %s", email, ip)
	if err := a.startSession(w, r, id); err != nil {
		a.serverError(w, err)
		return
	}
	dest := safeNext(next)
	if dest == "/" {
		dest = "/admin"
	}
	redirectTo(w, r, dest)
}

func (a *App) adminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.db.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	redirect(w, r, "/login")
}

// ---- events (a trek on a date) ----

type Event struct {
	ID, TrekID         int64
	TrekName, TrekSlug string
	Region             string
	Price              int
	StartDate          string
	Collected, Due     int // rupees marked paid / booked but not yet paid
	Seats, Taken       int // taken = people on approved/completed bookings
	Active             int // registrations still alive (not rejected/cancelled)
	Requested          int // registrations waiting for approval
	Status             string
	LeadID             int64
	LeadName           string
	TrekHidden         bool
	OpensAt            string // UTC time bookings open, empty = open once published (see phases.go)
}

func (e Event) Left() int       { return e.Seats - e.Taken }
func (e Event) Revenue() int    { return e.Taken * e.Price } // booked value
func (e Event) Past() bool      { return e.StartDate < today() }
func (e Event) Fill() int       { return pct(e.Taken, e.Seats) }
func (e Event) IsDraft() bool   { return e.Status == BatchDraft }
func (e Event) IsLive() bool    { return e.Status == BatchLive }
func (e Event) IsPending() bool { return e.Status == BatchPending }
func (e Event) Phase() string   { return phaseOf(e.StartDate, e.OpensAt, e.Left()) }

// MarshalJSON adds the values the console templates computed with Event's methods.
func (e Event) MarshalJSON() ([]byte, error) {
	type plain Event
	return json.Marshal(struct {
		plain
		Left, Revenue, Fill              int
		Past, IsDraft, IsLive, IsPending bool
		IsCancelled                      bool
		Phase, PhaseLabel                string
		OpensField, OpensLabel           string // datetime-local value and the readable time, in Indian time
	}{plain(e), e.Left(), e.Revenue(), e.Fill(), e.Past(), e.IsDraft(), e.IsLive(), e.IsPending(), e.Status == BatchCancelled,
		e.Phase(), phaseLabels[e.Phase()], opensAtField(e.OpensAt), opensAtLabel(e.OpensAt)})
}

func pct(n, of int) int {
	if of <= 0 {
		return 0
	}
	return n * 100 / of
}

const eventSelect = `
SELECT b.id, b.trek_id, t.name, t.slug, t.region, t.price, b.start_date, b.seats, b.status, b.opens_at,
       COALESCE(b.lead_id, 0), COALESCE(l.name, ''), t.active = 0,
       COALESCE((SELECT SUM(k.people) FROM bookings k WHERE k.batch_id = b.id AND k.status IN (` + confirmedStatuses + `)), 0),
       (SELECT COUNT(*) FROM bookings k WHERE k.batch_id = b.id AND k.status NOT IN ('rejected', 'cancelled')),
       (SELECT COUNT(*) FROM bookings k WHERE k.batch_id = b.id AND k.status = 'requested'),
       COALESCE((SELECT SUM(k.paid_amount) FROM bookings k WHERE k.batch_id = b.id AND k.paid_at != ''), 0),
       COALESCE((SELECT SUM(k.people) FROM bookings k WHERE k.batch_id = b.id AND k.status IN (` + confirmedStatuses + `) AND k.paid_at = ''), 0) * t.price
FROM batches b JOIN treks t ON t.id = b.trek_id LEFT JOIN leads l ON l.id = b.lead_id`

func scanEvent(s scanner) (Event, error) {
	var e Event
	err := s.Scan(&e.ID, &e.TrekID, &e.TrekName, &e.TrekSlug, &e.Region, &e.Price, &e.StartDate, &e.Seats, &e.Status, &e.OpensAt,
		&e.LeadID, &e.LeadName, &e.TrekHidden, &e.Taken, &e.Active, &e.Requested, &e.Collected, &e.Due)
	return e, err
}

func (a *App) queryEvents(where string, args ...any) ([]Event, error) {
	rows, err := a.db.Query(eventSelect+` `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (a *App) eventByID(id int64) (Event, error) {
	return scanEvent(a.db.QueryRow(eventSelect+` WHERE b.id = ?`, id))
}

type eventFilter struct {
	Key, Label   string
	Where, Order string `json:"-"`
	Count        int
}

var eventFilters = []eventFilter{
	{Key: "upcoming", Label: "Upcoming", Where: `b.start_date >= date('now', '+330 minutes') AND b.status IN ('live', 'draft', 'pending')`, Order: `b.start_date, b.id`},
	{Key: "draft", Label: "Drafts", Where: `b.status = 'draft'`, Order: `b.start_date, b.id`},
	{Key: "pending", Label: "Proposed by leads", Where: `b.status = 'pending'`, Order: `b.start_date, b.id`},
	{Key: "cancelled", Label: "Cancelled", Where: `b.status = 'cancelled'`, Order: `b.start_date DESC, b.id DESC`},
	{Key: "past", Label: "Past", Where: `b.start_date < date('now', '+330 minutes') AND b.status = 'live'`, Order: `b.start_date DESC, b.id DESC`},
	{Key: "all", Label: "All", Where: `1 = 1`, Order: `b.start_date DESC, b.id DESC`},
}

// consoleEvents lists events (a trek on a date). ?show= picks the tab and
// ?trek= narrows the list to one trek's dates.
func (a *App) consoleEvents(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("show")
	trek := int64(formInt(r, "trek"))
	pick := eventFilters[0]
	for _, f := range eventFilters {
		if f.Key == filter {
			pick = f
		}
	}
	trekCond, args := "", []any{}
	if trek > 0 {
		trekCond, args = " AND b.trek_id = ?", []any{trek}
	}
	// Each tab shows how many events it holds, so proposed dates aren't missed.
	tabs := slices.Clone(eventFilters)
	for i := range tabs {
		a.db.QueryRow(`SELECT COUNT(*) FROM batches b WHERE `+tabs[i].Where+trekCond, args...).Scan(&tabs[i].Count)
	}
	events, err := a.queryEvents(`WHERE `+pick.Where+trekCond+` ORDER BY `+pick.Order+` LIMIT 300`, args...)
	if err != nil {
		a.serverError(w, err)
		return
	}
	treks, err := a.listTreks(false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.render(w, r, "console_events.html", map[string]any{"Events": events, "Filter": pick.Key, "Filters": tabs, "Trek": trek, "Treks": treks})
}

func (a *App) renderEvent(w http.ResponseWriter, r *http.Request, e Event, errMsg string) {
	treks, err := a.listTreks(false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	leads, err := a.listLeads(true)
	if err != nil {
		a.serverError(w, err)
		return
	}
	data := map[string]any{"Event": e, "Treks": treks, "Leads": leads, "Today": today(), "Back": r.URL.Path,
		"Completed": e.ID == 0 && r.FormValue("completed") == "1"} // the "add a completed event" form
	if e.ID != 0 {
		if data["Bookings"], err = a.queryBookings(`WHERE k.batch_id = ? ORDER BY CASE k.status WHEN 'requested' THEN 0 WHEN 'approved' THEN 1 ELSE 2 END, k.id`, e.ID); err != nil {
			a.serverError(w, err)
			return
		}
		data["Album"] = a.albumInfo(e.ID)
	}
	if errMsg != "" {
		data["Err"] = errMsg
	}
	a.render(w, r, "console_event.html", data)
}

func (a *App) consoleEvent(w http.ResponseWriter, r *http.Request) {
	e := Event{Seats: 15, Status: BatchDraft}
	if id := pathID(r); id != 0 {
		var err error
		if e, err = a.eventByID(id); errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			a.serverError(w, err)
			return
		}
	} else if r.PathValue("id") != "" {
		http.NotFound(w, r)
		return
	} else if t := formInt(r, "trek"); t > 0 {
		e.TrekID = int64(t) // /admin/events/new?trek=3 pre-selects a trek
	}
	a.renderEvent(w, r, e, "")
}

// consoleSaveEvent creates a draft event, or edits an existing one. The
// "publish" button saves and publishes in one go.
func (a *App) consoleSaveEvent(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id == 0 && r.FormValue("completed") == "1" {
		a.consoleSaveCompleted(w, r)
		return
	}
	publish := r.FormValue("action") == "publish"
	e := Event{ID: id, TrekID: int64(formInt(r, "trek_id")), StartDate: r.FormValue("start_date"),
		Seats: formInt(r, "seats"), LeadID: int64(formInt(r, "lead_id")), Status: BatchDraft}
	opensForm := strings.TrimSpace(r.FormValue("opens_at"))
	if id != 0 {
		old, err := a.eventByID(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		e.TrekID, e.Status, e.Taken, e.Active = old.TrekID, old.Status, old.Taken, old.Active
		e.TrekName, e.Price = old.TrekName, old.Price
	}
	if _, err := time.Parse("2006-01-02", e.StartDate); err != nil {
		a.renderEvent(w, r, e, "Please pick a valid start date.")
		return
	}
	// New events must say when bookings open; an older event may leave it blank (open now).
	if opensForm != "" || id == 0 {
		var ok bool
		if e.OpensAt, ok = opensAtFromForm(opensForm); !ok {
			a.renderEvent(w, r, e, "Please set the date and time bookings open.")
			return
		}
	}
	if e.Seats < 1 || e.Seats > 500 || e.Seats < e.Taken {
		msg := "Group size must be between 1 and 500."
		if e.Seats < e.Taken {
			msg = fmt.Sprintf("%d seats are already confirmed, so the group size can't go below that.", e.Taken)
		}
		a.renderEvent(w, r, e, msg)
		return
	}
	var n int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM treks WHERE id = ?`, e.TrekID).Scan(&n); err != nil || n == 0 {
		a.renderEvent(w, r, e, "Please pick a trek from the list.")
		return
	}
	if publish {
		var price int
		a.db.QueryRow(`SELECT price FROM treks WHERE id = ?`, e.TrekID).Scan(&price)
		if price <= 0 {
			a.renderEvent(w, r, e, "This trek has no price yet. Set the price per person on the trek (Treks → Edit) before publishing.")
			return
		}
	}
	if id == 0 {
		status := BatchDraft
		if publish {
			status = BatchLive
		}
		res, err := a.db.Exec(`INSERT INTO batches (trek_id, lead_id, start_date, seats, status, opens_at) VALUES (?, ?, ?, ?, ?, ?)`,
			e.TrekID, nullID(int(e.LeadID)), e.StartDate, e.Seats, status, e.OpensAt)
		if err != nil {
			a.serverError(w, err)
			return
		}
		id, _ = res.LastInsertId()
		if publish {
			redirect(w, r, "/admin/events/%d?msg=event_published", id)
		} else {
			redirect(w, r, "/admin/events/%d?msg=event_created", id)
		}
		return
	}
	if _, err := a.db.Exec(`UPDATE batches SET lead_id = ?, start_date = ?, seats = ?, opens_at = ? WHERE id = ?`,
		nullID(int(e.LeadID)), e.StartDate, e.Seats, e.OpensAt, id); err != nil {
		a.serverError(w, err)
		return
	}
	if publish && e.Status == BatchDraft {
		a.db.Exec(`UPDATE batches SET status = 'live' WHERE id = ? AND status = 'draft'`, id)
		redirect(w, r, "/admin/events/%d?msg=event_published", id)
		return
	}
	redirect(w, r, "/admin/events/%d?msg=event_saved", id)
}

func (a *App) consoleEventStatus(w http.ResponseWriter, r *http.Request) {
	e, err := a.eventByID(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	to := r.FormValue("status")
	switch {
	case to == BatchLive && (e.IsDraft() || e.IsPending()):
		if e.Price <= 0 {
			redirect(w, r, "/admin/events/%d?err=no_price", e.ID)
			return
		}
	case to == BatchDraft && e.IsLive():
		if e.Active > 0 {
			redirect(w, r, "/admin/events/%d?err=event_has_bookings", e.ID)
			return
		}
	default:
		http.Error(w, "That status change isn't allowed.", http.StatusBadRequest)
		return
	}
	if _, err := a.db.Exec(`UPDATE batches SET status = ? WHERE id = ?`, to, e.ID); err != nil {
		a.serverError(w, err)
		return
	}
	if to == BatchLive {
		redirect(w, r, "/admin/events/%d?msg=event_published", e.ID)
	} else {
		redirect(w, r, "/admin/events/%d?msg=event_unpublished", e.ID)
	}
}

func (a *App) consoleDeleteEvent(w http.ResponseWriter, r *http.Request) {
	e, err := a.eventByID(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var n int
	a.db.QueryRow(`SELECT COUNT(*) FROM bookings WHERE batch_id = ?`, e.ID).Scan(&n)
	if n > 0 {
		redirect(w, r, "/admin/events/%d?err=batch_has_bookings", e.ID)
		return
	}
	if _, err := a.db.Exec(`DELETE FROM batches WHERE id = ?`, e.ID); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/events?msg=batch_deleted")
}

// ---- registrations ----

// The status choices on the registrations page. "active" is the default: the
// registrations that still count (cancelled and rejected ones are hidden).
type statusOption struct {
	Key, Label string
	Where      string `json:"-"`
}

var registrationStatuses = []statusOption{
	{"active", "Active (waiting, approved, trek done)", `k.status IN ('requested', 'approved', 'completed')`},
	{StatusRequested, "Waiting for approval", `k.status = 'requested'`},
	{"unpaid", "Approved, not paid yet", `k.status = 'approved' AND k.paid_at = ''`},
	{"paid", "Paid", `k.status IN ('approved', 'completed') AND k.paid_at != ''`},
	{StatusCompleted, "Trek done", `k.status = 'completed'`},
	{"closed", "Cancelled or rejected", `k.status IN ('cancelled', 'rejected')`},
	{"all", "Everything", ``},
}

// registrationFilter reads ?trek=, ?event=, ?status= and ?scope= and returns
// the SQL that selects the matching bookings. By default it shows the active
// registrations of upcoming events, across all treks.
func registrationFilter(r *http.Request) (where string, args []any, f map[string]any) {
	q := r.URL.Query()
	trek, event, status, scope := int64(formInt(r, "trek")), int64(formInt(r, "event")), q.Get("status"), q.Get("scope")
	if scope != "all" {
		scope = "current"
	}
	var conds []string
	if trek > 0 {
		conds, args = append(conds, "b.trek_id = ?"), append(args, trek)
	}
	// ?user= shows one customer's bookings (linked from the Customers page).
	user := int64(formInt(r, "user"))
	if user > 0 {
		conds, args = append(conds, "k.user_id = ?"), append(args, user)
	}
	switch {
	case event > 0:
		conds, args = append(conds, "b.id = ?"), append(args, event)
	case scope == "current":
		conds = append(conds, "b.start_date >= date('now', '+330 minutes')")
	}
	// Older links used plain "approved"; treat it like the other plain statuses.
	if status == StatusApproved {
		conds, args = append(conds, "k.status = ?"), append(args, status)
	} else {
		opt := registrationStatuses[0]
		for _, o := range registrationStatuses {
			if o.Key == status {
				opt = o
			}
		}
		status = opt.Key
		if opt.Where != "" {
			conds = append(conds, opt.Where)
		}
	}
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	return where, args, map[string]any{"Trek": trek, "Event": event, "Status": status, "Scope": scope, "CustomerID": user}
}

func (a *App) consoleRegistrations(w http.ResponseWriter, r *http.Request) {
	where, args, f := registrationFilter(r)
	bookings, err := a.queryBookings(where+` ORDER BY b.start_date, CASE WHEN k.status = 'approved' AND k.utr != '' AND k.paid_at = '' THEN 0 WHEN k.status = 'requested' THEN 1 WHEN k.status = 'approved' THEN 2 ELSE 3 END, k.id LIMIT 1000`, args...)
	if err != nil {
		a.serverError(w, err)
		return
	}
	// The date dropdown: with a trek chosen, every date of that trek (past ones
	// too); otherwise the upcoming dates (or all dates, when showing past events).
	evWhere, evArgs := `WHERE b.start_date >= date('now', '+330 minutes') AND b.status IN ('live', 'cancelled')`, []any{}
	if t, _ := f["Trek"].(int64); t > 0 {
		evWhere, evArgs = `WHERE b.trek_id = ? AND b.status IN ('live', 'cancelled')`, []any{t}
	} else if f["Scope"] == "all" {
		evWhere = `WHERE b.status IN ('live', 'cancelled')`
	}
	events, err := a.queryEvents(evWhere+` ORDER BY b.start_date, b.id LIMIT 300`, evArgs...)
	if err != nil {
		a.serverError(w, err)
		return
	}
	// A date picked from a link (say a past one) still shows in the dropdown.
	if id, _ := f["Event"].(int64); id > 0 && !slices.ContainsFunc(events, func(e Event) bool { return e.ID == id }) {
		if e, err := a.eventByID(id); err == nil {
			events = append(events, e)
		}
	}
	treks, err := a.listTreks(false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	// People in the list, and how many of them still count for the trek.
	people, activePeople := 0, 0
	for _, k := range bookings {
		people += k.People
		if k.Status == StatusApproved || k.Status == StatusCompleted || k.Status == StatusRequested {
			activePeople += k.People
		}
	}
	groups, err := a.groupBookings(bookings)
	if err != nil {
		a.serverError(w, err)
		return
	}
	f["Bookings"], f["Groups"], f["Events"], f["Statuses"], f["People"] = bookings, groups, events, registrationStatuses, people
	f["ActivePeople"], f["Registrations"], f["Treks"] = activePeople, len(bookings), treks
	if u, _ := f["CustomerID"].(int64); u > 0 {
		var name string
		a.db.QueryRow(`SELECT name FROM users WHERE id = ?`, u).Scan(&name)
		f["UserName"] = name
	}
	// Come back to the same filters, without the last action's message: otherwise
	// the next action would show the old one.
	back, q := *r.URL, r.URL.Query()
	q.Del("msg")
	q.Del("err")
	back.RawQuery = q.Encode()
	f["Back"] = back.RequestURI()
	f["Query"] = r.URL.RawQuery
	a.render(w, r, "console_registrations.html", f)
}

func (a *App) consoleRegistrationsCSV(w http.ResponseWriter, r *http.Request) {
	where, args, _ := registrationFilter(r)
	bookings, err := a.queryBookings(where+` ORDER BY b.start_date, k.id LIMIT 5000`, args...)
	if err != nil {
		a.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="registrations-`+today()+`.csv"`)
	c := csv.NewWriter(w)
	c.Write([]string{"Booking", "Status", "Trek", "Date", "Name", "Phone", "Email", "People", "Age", "Pickup",
		"Emergency contact", "Emergency phone", "Medical", "Note", "Booked on (IST)", "Amount due", "Paid amount", "Paid on (IST)"})
	for _, k := range bookings {
		email := k.UserEmail
		if strings.HasPrefix(email, "guest-") { // placeholder address of a guest booking
			email = ""
		}
		c.Write([]string{fmt.Sprint(k.ID), k.Status, k.TrekName, k.StartDate, csvSafe(k.UserName), k.UserPhone, email,
			fmt.Sprint(k.People), fmt.Sprint(k.Age), csvSafe(k.Pickup), csvSafe(k.EmergencyName), k.EmergencyPhone,
			csvSafe(k.Medical), csvSafe(k.Note), istStamp(k.CreatedAt), fmt.Sprint(k.Amount()), fmt.Sprint(k.PaidAmount), istStamp(k.PaidAt)})
	}
	c.Flush()
}

// csvSafe stops spreadsheet apps from running a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ---- dashboard ----

func (a *App) consoleDashboard(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Requested, Claimed, Pending, Drafts, LeadApps, UpcomingLive int
		Enquiries                                                   int
		Collected, ToCollect, Trekkers, WeekRegs                    int
		SeatsTaken, SeatsTotal                                      int
	}
	q := func(dest *int, sqlText string) { a.db.QueryRow(sqlText).Scan(dest) }
	q(&d.Requested, `SELECT COUNT(*) FROM bookings k JOIN batches b ON b.id = k.batch_id WHERE k.status = 'requested' AND b.start_date >= date('now', '+330 minutes')`)
	q(&d.Claimed, `SELECT COUNT(*) FROM bookings k JOIN batches b ON b.id = k.batch_id WHERE k.status = 'approved' AND k.utr != '' AND k.paid_at = '' AND b.start_date >= date('now', '+330 minutes')`)
	q(&d.Pending, `SELECT COUNT(*) FROM batches WHERE status = 'pending'`)
	q(&d.Drafts, `SELECT COUNT(*) FROM batches WHERE status = 'draft'`)
	q(&d.LeadApps, `SELECT COUNT(*) FROM leads WHERE status = 'pending'`)
	q(&d.Enquiries, `SELECT COUNT(*) FROM enquiries WHERE replied_at = ''`)
	q(&d.UpcomingLive, `SELECT COUNT(*) FROM batches WHERE status = 'live' AND start_date >= date('now', '+330 minutes')`)
	q(&d.Collected, `SELECT COALESCE(SUM(paid_amount), 0) FROM bookings WHERE paid_at != ''`)
	q(&d.ToCollect, `SELECT COALESCE(SUM(k.people * t.price), 0) FROM bookings k JOIN batches b ON b.id = k.batch_id JOIN treks t ON t.id = b.trek_id WHERE k.status IN (`+confirmedStatuses+`) AND k.paid_at = ''`)
	q(&d.Trekkers, `SELECT COALESCE(SUM(people), 0) FROM bookings WHERE status IN (`+confirmedStatuses+`)`)
	q(&d.WeekRegs, `SELECT COUNT(*) FROM bookings WHERE created_at >= datetime('now', '-7 days')`)
	q(&d.SeatsTotal, `SELECT COALESCE(SUM(seats), 0) FROM batches WHERE status = 'live' AND start_date >= date('now', '+330 minutes')`)
	q(&d.SeatsTaken, `SELECT COALESCE(SUM(k.people), 0) FROM bookings k JOIN batches b ON b.id = k.batch_id WHERE k.status IN (`+confirmedStatuses+`) AND b.status = 'live' AND b.start_date >= date('now', '+330 minutes')`)

	upcoming, err := a.queryEvents(`WHERE b.start_date >= date('now', '+330 minutes') AND b.status IN ('live', 'draft') ORDER BY b.start_date, b.id LIMIT 6`)
	if err != nil {
		a.serverError(w, err)
		return
	}
	// Payments to verify come first, then older-style requests waiting for approval.
	waiting, err := a.queryBookings(`WHERE (k.status = 'requested' OR (k.status = 'approved' AND k.utr != '' AND k.paid_at = ''))
AND b.start_date >= date('now', '+330 minutes') ORDER BY (k.utr != '') DESC, k.id DESC LIMIT 8`)
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.render(w, r, "console_dashboard.html", map[string]any{"D": d, "Upcoming": upcoming, "Bookings": waiting, "ShowEvent": true, "Back": "/admin",
		"Fill": pct(d.SeatsTaken, d.SeatsTotal)})
}
