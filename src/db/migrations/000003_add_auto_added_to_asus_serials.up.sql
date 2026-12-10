-- Mark serials accepted through the public form without being on ASUS's
-- authorized list (ASUS_SKIP_SERIAL_CHECK bypass). They are provisional until
-- reconciled against the real list. Serials loaded by the admin panel or from
-- ASUS keep the default FALSE.
ALTER TABLE asus_serials ADD COLUMN IF NOT EXISTS auto_added BOOLEAN NOT NULL DEFAULT FALSE;
