package store

import (
	"errors"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSeedsLoaded(t *testing.T) {
	s := newTestStore(t)
	svc, err := s.ListServices()
	if err != nil {
		t.Fatal(err)
	}
	if len(svc) != 4 {
		t.Fatalf("want 4 services, got %d", len(svc))
	}
	staff, err := s.ListStaff()
	if err != nil {
		t.Fatal(err)
	}
	if len(staff) != 3 {
		t.Fatalf("want 3 staff, got %d", len(staff))
	}
}

func TestPriceDisplay(t *testing.T) {
	cases := map[int]string{2500: "$25.00", 1500: "$15.00", 1800: "$18.00"}
	for cents, want := range cases {
		got := Service{PriceCents: cents}.PriceDisplay()
		if got != want {
			t.Errorf("%d → %s, want %s", cents, got, want)
		}
	}
}

func TestCreateAndGetBooking(t *testing.T) {
	s := newTestStore(t)
	id, err := s.CreateBooking(Booking{
		ServiceID: 1, StaffID: 1,
		CustomerName: "Pat", CustomerPhone: "555-0100",
		BookingDate: "2030-01-15", StartMinutes: 600, EndMinutes: 630,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	b, err := s.GetBooking(id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if b.CustomerName != "Pat" || b.StartTime() != "10:00" || b.EndTime() != "10:30" {
		t.Errorf("bad booking: %+v", b)
	}
	if b.ServiceName == "" || b.StaffName == "" {
		t.Errorf("join fields not hydrated: %+v", b)
	}
}

func TestOverlapRejected(t *testing.T) {
	s := newTestStore(t)
	base := Booking{
		ServiceID: 1, StaffID: 1,
		CustomerName: "Pat", CustomerPhone: "555-0100",
		BookingDate: "2030-01-15", StartMinutes: 600, EndMinutes: 630,
	}
	if _, err := s.CreateBooking(base); err != nil {
		t.Fatal(err)
	}

	overlap := base
	overlap.CustomerName = "Sam"
	overlap.StartMinutes = 615
	overlap.EndMinutes = 645
	if _, err := s.CreateBooking(overlap); !errors.Is(err, ErrSlotTaken) {
		t.Errorf("want ErrSlotTaken, got %v", err)
	}

	// Same time but a different staff member is fine.
	diffStaff := base
	diffStaff.StaffID = 2
	if _, err := s.CreateBooking(diffStaff); err != nil {
		t.Errorf("different staff should not conflict: %v", err)
	}

	// Adjacent slot (ends exactly when next starts) is fine.
	adj := base
	adj.StartMinutes = 630
	adj.EndMinutes = 660
	if _, err := s.CreateBooking(adj); err != nil {
		t.Errorf("adjacent slot should not conflict: %v", err)
	}
}

func TestBookedRanges(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.CreateBooking(Booking{
		ServiceID: 1, StaffID: 1,
		CustomerName: "A", CustomerPhone: "555-0100",
		BookingDate: "2030-01-15", StartMinutes: 600, EndMinutes: 630,
	}); err != nil {
		t.Fatal(err)
	}
	ranges, err := s.BookedRanges(1, "2030-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(ranges) != 1 || ranges[0] != [2]int{600, 630} {
		t.Errorf("got %v", ranges)
	}
}

func TestListBookingsOrder(t *testing.T) {
	s := newTestStore(t)
	for i, name := range []string{"first", "second", "third"} {
		if _, err := s.CreateBooking(Booking{
			ServiceID: 1, StaffID: 1,
			CustomerName: name, CustomerPhone: "555-0100",
			BookingDate:  "2030-01-15",
			StartMinutes: 600 + i*30, EndMinutes: 630 + i*30,
		}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListBookings()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].CustomerName != "third" {
		t.Errorf("want newest first, got %+v", list)
	}
}

func TestNotFound(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.GetBooking(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if _, err := s.GetService(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if _, err := s.GetStaff(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}
