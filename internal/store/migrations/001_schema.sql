CREATE TABLE IF NOT EXISTS services (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE,
    price_cents INTEGER NOT NULL,
    duration_min INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS staff (
    id    INTEGER PRIMARY KEY AUTOINCREMENT,
    name  TEXT    NOT NULL UNIQUE,
    title TEXT    NOT NULL,
    bio   TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS bookings (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    service_id   INTEGER NOT NULL REFERENCES services(id),
    staff_id     INTEGER NOT NULL REFERENCES staff(id),
    customer_name  TEXT NOT NULL,
    customer_phone TEXT NOT NULL,
    booking_date   TEXT NOT NULL,
    start_minutes  INTEGER NOT NULL,
    end_minutes    INTEGER NOT NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bookings_staff_date
    ON bookings(staff_id, booking_date);

INSERT OR IGNORE INTO services (name, price_cents, duration_min) VALUES
    ('Haircut',           2500, 30),
    ('Beard trim',        1500, 15),
    ('Haircut + beard',   3500, 45),
    ('Kid''s cut',        1800, 25);

INSERT OR IGNORE INTO staff (name, title, bio) VALUES
    ('Alex',   'Master barber', '10 years of fades, tapers, and classic cuts.'),
    ('Sam',    'Stylist',       '5 years styling modern looks and color.'),
    ('Jordan', 'Barber',        '3 years sharpening clean lines and beards.');
