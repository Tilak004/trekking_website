package main

import (
	"database/sql"
	"net/http"
	"strings"
)

// Extra trek details shown on the trek page:
//
//   - trail status: admins mark a trail open or closed (forest department,
//     monsoon) with a short note; the trek page and cards show it.
//   - pickup times: each pickup line can carry a time after a "|",
//     e.g. "Majestic, Shanthala Silks | 11:00 PM".
//   - packing list by category: a line ending in ":" in "What to carry"
//     starts a group, e.g. "Clothing:".

const (
	TrailOpen   = "open"
	TrailClosed = "closed"
)

// Pickups are two Bangalore stops; there is no "reach the base directly" option.
// Treks still on the old default list, and the matching default FAQ, are updated
// on startup.
const (
	oldDefaultPickups = "Bangalore - Majestic\nBangalore - Silk Board\nReach base village directly"
	defaultPickups    = "Near BMS College, Basavanagudi\nBanashankari bus stand"
	oldBaseFAQ        = "Can I join directly at the base village?\nYes. Choose \"Reach base village directly\" as your pickup point and we'll share the meeting point and time."
	newBoardFAQ       = "Where do we board?\nAt one of two pickup points in Bangalore: near BMS College, Basavanagudi, or Banashankari bus stand. Pick one when you book and we'll share the exact time on WhatsApp."
	// booking moved from free requests to an instant seat hold paid by UPI QR
	oldPayFAQ  = "Do I need to pay to request a seat?\nNo. Booking requests are free. We confirm your seat over WhatsApp or a call and share payment details then."
	bookingFAQ = "How do I book and pay?\nPick a date and fill in your details. Your seat is held for 10 minutes while you pay by scanning the UPI QR code, and we confirm your seat on WhatsApp once we see the payment."
)

func migratePickups(db *sql.DB) {
	db.Exec(`UPDATE treks SET pickup_points = ? WHERE pickup_points = ?`, defaultPickups, oldDefaultPickups)
	db.Exec(`UPDATE treks SET faqs = replace(faqs, ?, ?) WHERE instr(faqs, ?) > 0`, oldBaseFAQ, newBoardFAQ, oldBaseFAQ)
}

// migrateBookingFAQ swaps the old "booking requests are free" FAQ for the
// current booking flow, only where the text is still exactly the starter text.
func migrateBookingFAQ(db *sql.DB) {
	db.Exec(`UPDATE treks SET faqs = replace(faqs, ?, ?) WHERE instr(faqs, ?) > 0`, oldPayFAQ, bookingFAQ, oldPayFAQ)
	db.Exec(`UPDATE settings SET value = replace(value, ?, ?) WHERE key = 'default_faqs' AND instr(value, ?) > 0`, oldPayFAQ, bookingFAQ, oldPayFAQ)
}

// migrateOriginalPrice adds the trek's "was" price, shown struck through next to
// the real price (e.g. ₹1,499 → ₹1,099). A new column, 0 for every existing
// trek, so nothing changes until an admin sets it. Trekkers always pay Price.
func migrateOriginalPrice(db *sql.DB) {
	db.Exec(`ALTER TABLE treks ADD COLUMN original_price INTEGER NOT NULL DEFAULT 0`)
}

func migrateTrailStatus(db *sql.DB) {
	db.Exec(`ALTER TABLE treks ADD COLUMN trail_status TEXT NOT NULL DEFAULT ''`)
	db.Exec(`ALTER TABLE treks ADD COLUMN trail_note TEXT NOT NULL DEFAULT ''`)
	db.Exec(`ALTER TABLE treks ADD COLUMN trail_updated TEXT NOT NULL DEFAULT ''`)
}

// adminSetTrailStatus saves a trek's trail status and note, stamped with today's date.
func (a *App) adminSetTrailStatus(w http.ResponseWriter, r *http.Request) {
	status := r.FormValue("trail_status")
	if status != TrailOpen && status != TrailClosed {
		status = ""
	}
	id := pathID(r)
	if _, err := a.db.Exec(`UPDATE treks SET trail_status = ?, trail_note = ?, trail_updated = date('now') WHERE id = ?`,
		status, trimTo(r.FormValue("trail_note"), 160), id); err != nil {
		a.serverError(w, err)
		return
	}
	redirect(w, r, "/admin/treks/%d?msg=saved", id)
}

// Pickup is one pickup point, with an optional time.
type Pickup struct{ Place, Time string }

// Label is how a pickup is shown in the booking form and stored on a booking.
func (p Pickup) Label() string {
	if p.Time == "" {
		return p.Place
	}
	return p.Place + " · " + p.Time
}

func parsePickups(text string) []Pickup {
	var out []Pickup
	for _, line := range splitLines(text) {
		place, at, _ := strings.Cut(line, "|")
		if p := (Pickup{strings.TrimSpace(place), strings.TrimSpace(at)}); p.Place != "" {
			out = append(out, p)
		}
	}
	return out
}

// migrateReturnTime moves the "12:00 PM · Arrive in Bangalore" step of the
// itineraries to "2:00 – 3:00 PM" (late arrivals and breakfast stops make noon
// unrealistic). It runs once: a trek set back to 12:00 PM afterwards in the
// admin console is left alone. Only that exact step changes.
func migrateReturnTime(db *sql.DB) {
	const done = "migrated_return_time_2pm"
	var n int
	if db.QueryRow(`SELECT COUNT(*) FROM settings WHERE key = ?`, done).Scan(&n); n > 0 {
		return
	}
	for _, nl := range []string{"\r\n", "\n"} {
		db.Exec(`UPDATE treks SET itinerary = replace(itinerary, ?, ?) WHERE instr(itinerary, ?) > 0`,
			"12:00 PM"+nl+"Arrive in Bangalore", "2:00 – 3:00 PM"+nl+"Arrive in Bangalore", "12:00 PM"+nl+"Arrive in Bangalore")
	}
	db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, datetime('now'))`, done)
}
