package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gcherkasov/vibe-barbershop/internal/store"
	"github.com/gcherkasov/vibe-barbershop/internal/templates"
)

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	r, err := templates.New()
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	h := New(s, r)
	// Freeze to a known Monday so our date math is deterministic.
	h.now = func() time.Time { return time.Date(2030, 1, 14, 9, 0, 0, 0, time.Local) }
	return h
}

func do(t *testing.T, h *Handler, method, target string, body url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	h.Router().ServeHTTP(w, r)
	return w
}

func TestHealthz(t *testing.T) {
	h := newTestHandler(t)
	w := do(t, h, "GET", "/healthz", nil)
	if w.Code != 200 || w.Body.String() != "ok" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}

func TestIndex(t *testing.T) {
	h := newTestHandler(t)
	w := do(t, h, "GET", "/", nil)
	if w.Code != 200 {
		t.Fatalf("code %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Book an appointment") {
		t.Errorf("missing CTA")
	}
	if !strings.Contains(body, "Haircut") {
		t.Errorf("missing service")
	}
}

func TestBookFormGet(t *testing.T) {
	h := newTestHandler(t)
	w := do(t, h, "GET", "/book", nil)
	if w.Code != 200 {
		t.Fatalf("code %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Confirm booking") {
		t.Errorf("missing submit")
	}
	if !strings.Contains(body, "10:00") || !strings.Contains(body, "18:30") {
		t.Errorf("missing time slots")
	}
}

func TestBookSubmitValid(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2030-01-15"}, "time": {"11:00"},
		"name": {"Pat Morgan"}, "phone": {"555-0100"},
	}
	w := do(t, h, "POST", "/book", form)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("code %d body=%q", w.Code, w.Body.String())
	}
	loc := w.Header().Get("Location")
	if !strings.HasPrefix(loc, "/booking/") || !strings.HasSuffix(loc, "/confirmation") {
		t.Errorf("bad location: %q", loc)
	}

	// Confirmation page renders.
	w2 := do(t, h, "GET", loc, nil)
	if w2.Code != 200 {
		t.Fatalf("confirm code %d", w2.Code)
	}
	if !strings.Contains(w2.Body.String(), "Pat Morgan") {
		t.Errorf("name missing from confirmation")
	}

	// It shows up on the bookings list.
	w3 := do(t, h, "GET", "/bookings", nil)
	if w3.Code != 200 {
		t.Fatalf("list code %d", w3.Code)
	}
	if !strings.Contains(w3.Body.String(), "Pat Morgan") {
		t.Errorf("name missing from list")
	}
}

func TestBookSubmitRejectsPastDate(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2020-01-01"}, "time": {"11:00"},
		"name": {"Pat"}, "phone": {"555-0100"},
	}
	w := do(t, h, "POST", "/book", form)
	if w.Code != 200 {
		t.Fatalf("want 200 form re-render, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Date must be") {
		t.Errorf("want date error")
	}
}

func TestBookSubmitRejectsSunday(t *testing.T) {
	h := newTestHandler(t)
	// 2030-01-20 is a Sunday.
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2030-01-20"}, "time": {"11:00"},
		"name": {"Pat"}, "phone": {"555-0100"},
	}
	w := do(t, h, "POST", "/book", form)
	if !strings.Contains(w.Body.String(), "Date must be") {
		t.Errorf("want sunday rejection")
	}
}

func TestBookSubmitRejectsShortName(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2030-01-15"}, "time": {"11:00"},
		"name": {"P"}, "phone": {"555-0100"},
	}
	w := do(t, h, "POST", "/book", form)
	if !strings.Contains(w.Body.String(), "Name must be") {
		t.Errorf("want name error")
	}
}

func TestBookSubmitRejectsBadPhone(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2030-01-15"}, "time": {"11:00"},
		"name": {"Pat"}, "phone": {"abc"},
	}
	w := do(t, h, "POST", "/book", form)
	if !strings.Contains(w.Body.String(), "Phone must be") {
		t.Errorf("want phone error")
	}
}

func TestBookSubmitRejectsOverlap(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{
		"service_id": {"1"}, "staff_id": {"1"},
		"date": {"2030-01-15"}, "time": {"11:00"},
		"name": {"Pat"}, "phone": {"555-0100"},
	}
	if w := do(t, h, "POST", "/book", form); w.Code != http.StatusSeeOther {
		t.Fatalf("first book failed: %d", w.Code)
	}
	w := do(t, h, "POST", "/book", form)
	if w.Code != 200 {
		t.Fatalf("want 200 re-render on overlap, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "just taken") {
		t.Errorf("want overlap error, body=%s", w.Body.String())
	}
}

func TestConfirmationNotFound(t *testing.T) {
	h := newTestHandler(t)
	w := do(t, h, "GET", "/booking/999/confirmation", nil)
	if w.Code != 404 {
		t.Errorf("want 404, got %d", w.Code)
	}
}

func TestParseTimeSlot(t *testing.T) {
	cases := []struct {
		in    string
		want  int
		valid bool
	}{
		{"10:00", 600, true},
		{"18:30", 1110, true},
		{"19:00", 0, false}, // exclusive upper
		{"09:30", 0, false}, // before open
		{"10:15", 0, false}, // not on step
		{"foo", 0, false},
	}
	for _, c := range cases {
		got, ok := parseTimeSlot(c.in)
		if ok != c.valid || (ok && got != c.want) {
			t.Errorf("%q: got (%d,%v), want (%d,%v)", c.in, got, ok, c.want, c.valid)
		}
	}
}
