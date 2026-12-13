// Package store is the SQLite persistence layer.
package store

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store wraps a SQLite connection.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) a SQLite database at dsn and applies migrations.
// Use ":memory:" for an in-memory DB.
func Open(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite is single-writer; cap connections to avoid "database is locked".
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying DB handle.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	for _, e := range entries {
		sqlBytes, err := migrations.ReadFile("migrations/" + e.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", e.Name(), err)
		}
		if _, err := s.db.Exec(string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", e.Name(), err)
		}
	}
	return nil
}

// Service is a bookable service.
type Service struct {
	ID          int64
	Name        string
	PriceCents  int
	DurationMin int
}

// PriceDisplay renders the service price as "$25.00".
func (s Service) PriceDisplay() string {
	return fmt.Sprintf("$%d.%02d", s.PriceCents/100, s.PriceCents%100)
}

// Staff is a barber or stylist.
type Staff struct {
	ID    int64
	Name  string
	Title string
	Bio   string
}

// Booking is a saved appointment.
type Booking struct {
	ID            int64
	ServiceID     int64
	StaffID       int64
	CustomerName  string
	CustomerPhone string
	BookingDate   string // YYYY-MM-DD
	StartMinutes  int    // minutes since 00:00
	EndMinutes    int
	CreatedAt     time.Time

	// Hydrated fields (filled by join queries).
	ServiceName string
	StaffName   string
	PriceCents  int
}

// StartTime renders start as "10:30".
func (b Booking) StartTime() string { return fmtMinutes(b.StartMinutes) }

// PriceDisplay renders the booking's service price as "$25.00".
func (b Booking) PriceDisplay() string {
	return fmt.Sprintf("$%d.%02d", b.PriceCents/100, b.PriceCents%100)
}

// EndTime renders end as "11:00".
func (b Booking) EndTime() string { return fmtMinutes(b.EndMinutes) }

func fmtMinutes(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// ListServices returns all services ordered by id.
func (s *Store) ListServices() ([]Service, error) {
	rows, err := s.db.Query(`SELECT id, name, price_cents, duration_min FROM services ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Service
	for rows.Next() {
		var sv Service
		if err := rows.Scan(&sv.ID, &sv.Name, &sv.PriceCents, &sv.DurationMin); err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

// GetService fetches a single service by id.
func (s *Store) GetService(id int64) (Service, error) {
	var sv Service
	err := s.db.QueryRow(
		`SELECT id, name, price_cents, duration_min FROM services WHERE id = ?`, id,
	).Scan(&sv.ID, &sv.Name, &sv.PriceCents, &sv.DurationMin)
	if errors.Is(err, sql.ErrNoRows) {
		return Service{}, ErrNotFound
	}
	return sv, err
}

// ListStaff returns all staff ordered by id.
func (s *Store) ListStaff() ([]Staff, error) {
	rows, err := s.db.Query(`SELECT id, name, title, bio FROM staff ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Staff
	for rows.Next() {
		var st Staff
		if err := rows.Scan(&st.ID, &st.Name, &st.Title, &st.Bio); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// GetStaff fetches a single staff member by id.
func (s *Store) GetStaff(id int64) (Staff, error) {
	var st Staff
	err := s.db.QueryRow(
		`SELECT id, name, title, bio FROM staff WHERE id = ?`, id,
	).Scan(&st.ID, &st.Name, &st.Title, &st.Bio)
	if errors.Is(err, sql.ErrNoRows) {
		return Staff{}, ErrNotFound
	}
	return st, err
}

// ErrNotFound is returned when a lookup yields no row.
var ErrNotFound = errors.New("not found")

// ErrSlotTaken is returned when a booking overlaps an existing one.
var ErrSlotTaken = errors.New("slot already booked")

// BookedRanges returns [start,end) minute ranges already booked
// for the given staff on the given date.
func (s *Store) BookedRanges(staffID int64, date string) ([][2]int, error) {
	rows, err := s.db.Query(
		`SELECT start_minutes, end_minutes FROM bookings
         WHERE staff_id = ? AND booking_date = ?`,
		staffID, date,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]int
	for rows.Next() {
		var a, b int
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		out = append(out, [2]int{a, b})
	}
	return out, rows.Err()
}

// CreateBooking inserts a new booking. It fails with ErrSlotTaken if the
// [start,end) range overlaps any existing booking for that staff+date.
func (s *Store) CreateBooking(b Booking) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var conflicts int
	err = tx.QueryRow(
		`SELECT COUNT(*) FROM bookings
         WHERE staff_id = ? AND booking_date = ?
           AND start_minutes < ? AND end_minutes > ?`,
		b.StaffID, b.BookingDate, b.EndMinutes, b.StartMinutes,
	).Scan(&conflicts)
	if err != nil {
		return 0, err
	}
	if conflicts > 0 {
		return 0, ErrSlotTaken
	}

	res, err := tx.Exec(
		`INSERT INTO bookings
         (service_id, staff_id, customer_name, customer_phone,
          booking_date, start_minutes, end_minutes)
         VALUES (?, ?, ?, ?, ?, ?, ?)`,
		b.ServiceID, b.StaffID, b.CustomerName, b.CustomerPhone,
		b.BookingDate, b.StartMinutes, b.EndMinutes,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

const bookingSelect = `
    SELECT b.id, b.service_id, b.staff_id, b.customer_name, b.customer_phone,
           b.booking_date, b.start_minutes, b.end_minutes, b.created_at,
           s.name, s.price_cents, st.name
    FROM bookings b
    JOIN services s  ON s.id  = b.service_id
    JOIN staff    st ON st.id = b.staff_id
`

func scanBooking(rs interface {
	Scan(dest ...any) error
}) (Booking, error) {
	var b Booking
	err := rs.Scan(
		&b.ID, &b.ServiceID, &b.StaffID, &b.CustomerName, &b.CustomerPhone,
		&b.BookingDate, &b.StartMinutes, &b.EndMinutes, &b.CreatedAt,
		&b.ServiceName, &b.PriceCents, &b.StaffName,
	)
	return b, err
}

// GetBooking returns a hydrated booking by id.
func (s *Store) GetBooking(id int64) (Booking, error) {
	row := s.db.QueryRow(bookingSelect+` WHERE b.id = ?`, id)
	b, err := scanBooking(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Booking{}, ErrNotFound
	}
	return b, err
}

// ListBookings returns bookings ordered by created_at DESC.
func (s *Store) ListBookings() ([]Booking, error) {
	rows, err := s.db.Query(bookingSelect + ` ORDER BY b.created_at DESC, b.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
