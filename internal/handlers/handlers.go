// Package handlers wires HTTP routes to the store and templates.
package handlers

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/gcherkasov/vibe-barbershop/internal/store"
	"github.com/gcherkasov/vibe-barbershop/internal/templates"
)

// Handler is the application HTTP handler.
type Handler struct {
	store *store.Store
	tmpl  *templates.Renderer
	// now is overridable in tests.
	now func() time.Time
}

// New returns a Handler mounted on a chi router.
func New(s *store.Store, t *templates.Renderer) *Handler {
	return &Handler{store: s, tmpl: t, now: time.Now}
}

// Router returns a chi router with all routes registered.
func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", h.healthz)
	r.Get("/", h.index)
	r.Get("/book", h.bookForm)
	r.Post("/book", h.bookSubmit)
	r.Get("/booking/{id}/confirmation", h.confirmation)
	r.Get("/bookings", h.listBookings)
	return r
}

const (
	openMinutes  = 10 * 60 // 10:00
	closeMinutes = 19 * 60 // 19:00
	slotStep     = 30
	dateLayout   = "2006-01-02"
	maxAhead     = 14
)

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	svc, err := h.store.ListServices()
	if err != nil {
		h.serverError(w, err)
		return
	}
	staff, err := h.store.ListStaff()
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.render(w, "index", map[string]any{
		"Title":    "Home",
		"Services": svc,
		"Staff":    staff,
	})
}

// bookFormData is the data passed to the booking form template.
type bookFormData struct {
	ServiceID int64
	StaffID   int64
	Date      string
	Time      string
	Name      string
	Phone     string
}

func (h *Handler) bookForm(w http.ResponseWriter, r *http.Request) {
	h.renderBookForm(w, bookFormData{Date: h.today()}, nil)
}

func (h *Handler) renderBookForm(w http.ResponseWriter, form bookFormData, errs []string) {
	svc, err := h.store.ListServices()
	if err != nil {
		h.serverError(w, err)
		return
	}
	staff, err := h.store.ListStaff()
	if err != nil {
		h.serverError(w, err)
		return
	}
	slots := timeSlots()
	h.render(w, "book", map[string]any{
		"Title":     "Book",
		"Services":  svc,
		"Staff":     staff,
		"Form":      form,
		"Errors":    errs,
		"TimeSlots": slots,
		"MinDate":   h.today(),
		"MaxDate":   h.now().AddDate(0, 0, maxAhead).Format(dateLayout),
	})
}

var phoneRE = regexp.MustCompile(`^[0-9 +\-]+$`)

func (h *Handler) bookSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	form := bookFormData{
		Date:  strings.TrimSpace(r.FormValue("date")),
		Time:  strings.TrimSpace(r.FormValue("time")),
		Name:  strings.TrimSpace(r.FormValue("name")),
		Phone: strings.TrimSpace(r.FormValue("phone")),
	}
	form.ServiceID, _ = strconv.ParseInt(r.FormValue("service_id"), 10, 64)
	form.StaffID, _ = strconv.ParseInt(r.FormValue("staff_id"), 10, 64)

	var errs []string

	if len(form.Name) < 2 || len(form.Name) > 50 {
		errs = append(errs, "Name must be 2–50 characters.")
	}
	if n := len(form.Phone); n < 7 || n > 20 || !phoneRE.MatchString(form.Phone) {
		errs = append(errs, "Phone must be 7–20 characters of digits, spaces, +, or -.")
	}

	svc, err := h.store.GetService(form.ServiceID)
	if errors.Is(err, store.ErrNotFound) {
		errs = append(errs, "Please choose a service.")
	} else if err != nil {
		h.serverError(w, err)
		return
	}

	if _, err := h.store.GetStaff(form.StaffID); errors.Is(err, store.ErrNotFound) {
		errs = append(errs, "Please choose a barber.")
	} else if err != nil {
		h.serverError(w, err)
		return
	}

	date, dateOK := h.parseDate(form.Date)
	if !dateOK {
		errs = append(errs, "Date must be today or within the next 14 days (we're closed Sundays).")
	}

	start, timeOK := parseTimeSlot(form.Time)
	if !timeOK {
		errs = append(errs, "Pick a start time between 10:00 and 19:00 on a 30-minute boundary.")
	}

	// Short-circuit before overlap check if we don't have usable data.
	if len(errs) > 0 || !dateOK || !timeOK || svc.ID == 0 {
		h.renderBookForm(w, form, errs)
		return
	}

	end := start + svc.DurationMin
	if end > closeMinutes {
		errs = append(errs, "That service doesn't fit before closing at 19:00. Try an earlier slot.")
		h.renderBookForm(w, form, errs)
		return
	}

	id, err := h.store.CreateBooking(store.Booking{
		ServiceID:     form.ServiceID,
		StaffID:       form.StaffID,
		CustomerName:  form.Name,
		CustomerPhone: form.Phone,
		BookingDate:   date.Format(dateLayout),
		StartMinutes:  start,
		EndMinutes:    end,
	})
	if errors.Is(err, store.ErrSlotTaken) {
		errs = append(errs, "That slot was just taken. Please pick another time.")
		h.renderBookForm(w, form, errs)
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	http.Redirect(w, r, "/booking/"+strconv.FormatInt(id, 10)+"/confirmation", http.StatusSeeOther)
}

func (h *Handler) confirmation(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	b, err := h.store.GetBooking(id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.render(w, "confirmation", map[string]any{
		"Title":   "Confirmed",
		"Booking": b,
	})
}

func (h *Handler) listBookings(w http.ResponseWriter, _ *http.Request) {
	list, err := h.store.ListBookings()
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.render(w, "bookings", map[string]any{
		"Title":    "Bookings",
		"Bookings": list,
	})
}

func (h *Handler) today() string { return h.now().Format(dateLayout) }

func (h *Handler) parseDate(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(dateLayout, s, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	today := h.now().In(time.Local)
	todayMidnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	if t.Before(todayMidnight) {
		return time.Time{}, false
	}
	if t.After(todayMidnight.AddDate(0, 0, maxAhead)) {
		return time.Time{}, false
	}
	if t.Weekday() == time.Sunday {
		return time.Time{}, false
	}
	return t, true
}

func parseTimeSlot(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(s[:2])
	m, err2 := strconv.Atoi(s[3:])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	total := h*60 + m
	if total < openMinutes || total >= closeMinutes {
		return 0, false
	}
	if total%slotStep != 0 {
		return 0, false
	}
	return total, true
}

func timeSlots() []string {
	out := make([]string, 0, (closeMinutes-openMinutes)/slotStep)
	for m := openMinutes; m < closeMinutes; m += slotStep {
		out = append(out, formatMinutes(m))
	}
	return out
}

func formatMinutes(m int) string {
	h, r := m/60, m%60
	return padInt(h) + ":" + padInt(r)
}

func padInt(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.Render(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
	}
}

func (h *Handler) serverError(w http.ResponseWriter, err error) {
	log.Printf("server error: %v", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}
