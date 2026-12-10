-- ASUS extended warranty campaign ("ASUS TE DA +MÁS")

-- Authorized serial numbers, preloaded from the list provided by ASUS.
-- Serial numbers are stored normalized (uppercase, trimmed).
CREATE TABLE IF NOT EXISTS asus_serials (
    id SERIAL PRIMARY KEY,
    serial_number VARCHAR(64) UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TYPE asus_registration_status AS ENUM ('PENDIENTE', 'EN PROCESO', 'COMPLETADO', 'RECHAZADO');

CREATE TABLE IF NOT EXISTS asus_registrations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(255) NOT NULL,
    dni VARCHAR(8) NOT NULL,
    phone VARCHAR(9) NOT NULL,
    email VARCHAR(255) NOT NULL,
    serial_id INT UNIQUE NOT NULL REFERENCES asus_serials(id),
    receipt_filename VARCHAR(255) NOT NULL,
    status asus_registration_status NOT NULL DEFAULT 'PENDIENTE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS asus_registrations_dni_idx ON asus_registrations (dni);
