package service

import (
	"alc/config"
	"alc/model/asus"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

type Asus struct {
	db *pgxpool.Pool
	// skipSerialCheck, when true (ASUS_SKIP_SERIAL_CHECK), lets the public
	// form accept any syntactically valid serial that is not yet on ASUS's
	// authorized list. Duplicates are still rejected.
	skipSerialCheck bool
}

func NewAsusService(db *pgxpool.Pool, skipSerialCheck bool) Asus {
	return Asus{
		db:              db,
		skipSerialCheck: skipSerialCheck,
	}
}

// asusSerialSyntaxRegexp is the shape of a valid ASUS serial: exactly 15
// characters, starting with a letter, the rest letters or digits (checked
// against the already-normalized, uppercased, space-stripped form).
var asusSerialSyntaxRegexp = regexp.MustCompile(`^[A-Z][A-Z0-9]{14}$`)

// NormalizeSerial uppercases a serial number and removes every whitespace
// character so it matches the normalized form stored in asus_serials.
func (as Asus) NormalizeSerial(sn string) string {
	return strings.ToUpper(strings.Join(strings.Fields(sn), ""))
}

// ValidSerialSyntax reports whether a serial number is syntactically valid,
// independent of ASUS's authorized list.
func (as Asus) ValidSerialSyntax(sn string) bool {
	return asusSerialSyntaxRegexp.MatchString(as.NormalizeSerial(sn))
}

// GetSerialStatus checks a serial number against the preloaded list of
// authorized serials and whether it was already used in a registration.
func (as Asus) GetSerialStatus(sn string) (asus.SerialStatus, error) {
	sn = as.NormalizeSerial(sn)
	var registered bool
	err := as.db.QueryRow(context.Background(), `
SELECT EXISTS (SELECT 1 FROM asus_registrations r WHERE r.serial_id = s.id)
FROM asus_serials s
WHERE s.serial_number = $1`, sn).Scan(&registered)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not on the authorized list. When the check is bypassed, accept any
		// syntactically valid serial; it is created on registration.
		if as.skipSerialCheck && as.ValidSerialSyntax(sn) {
			return asus.SerialValid, nil
		}
		return asus.SerialInvalid, nil
	}
	if err != nil {
		return asus.SerialInvalid, echo.NewHTTPError(http.StatusInternalServerError, "Error al validar el número de serie")
	}
	if registered {
		return asus.SerialRegistered, nil
	}
	return asus.SerialValid, nil
}

// SaveReceipt stores the uploaded receipt in the private uploads directory
// and returns the generated filename.
func (as Asus) SaveReceipt(file *multipart.FileHeader) (string, error) {
	src, err := file.Open()
	if err != nil {
		return "", echo.NewHTTPError(http.StatusInternalServerError, "Error al abrir el comprobante")
	}
	defer src.Close()

	if err := os.MkdirAll(config.ASUS_RECEIPTS_SAVEDIR, 0o755); err != nil {
		return "", echo.NewHTTPError(http.StatusInternalServerError, "Error al guardar el comprobante")
	}
	dst, err := os.CreateTemp(config.ASUS_RECEIPTS_SAVEDIR, "*"+strings.ToLower(filepath.Ext(file.Filename)))
	if err != nil {
		return "", echo.NewHTTPError(http.StatusInternalServerError, "Error al guardar el comprobante")
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return "", echo.NewHTTPError(http.StatusInternalServerError, "Error al guardar el comprobante")
	}
	return filepath.Base(dst.Name()), nil
}

// InsertRegistration inserts a new warranty registration. The serial number
// must exist in asus_serials and not be registered yet.
func (as Asus) InsertRegistration(reg asus.Registration) (uuid.UUID, error) {
	sn := as.NormalizeSerial(reg.SerialNumber)

	var serialId int
	err := as.db.QueryRow(context.Background(), `
SELECT id
FROM asus_serials
WHERE serial_number = $1`, sn).Scan(&serialId)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not on the authorized list. Reject unless the check is bypassed and
		// the serial is syntactically valid, in which case add it as a
		// provisional (auto_added) serial and register against it.
		if !as.skipSerialCheck || !as.ValidSerialSyntax(sn) {
			return uuid.Nil, echo.NewHTTPError(http.StatusBadRequest, "El número de serie no es válido para esta campaña")
		}
		err = as.db.QueryRow(context.Background(), `
INSERT INTO asus_serials (serial_number, auto_added)
VALUES ($1, TRUE)
ON CONFLICT (serial_number) DO UPDATE SET serial_number = EXCLUDED.serial_number
RETURNING id`, sn).Scan(&serialId)
		if err != nil {
			return uuid.Nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al registrar el número de serie")
		}
	} else if err != nil {
		return uuid.Nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al validar el número de serie")
	}

	var id uuid.UUID
	err = as.db.QueryRow(context.Background(), `
INSERT INTO asus_registrations (name, dni, phone, email, serial_id, receipt_filename)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id`, reg.Name, reg.DNI, reg.Phone, reg.Email, serialId, reg.ReceiptFilename).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return uuid.Nil, echo.NewHTTPError(http.StatusConflict, "Este número de serie ya fue registrado")
		}
		return uuid.Nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al registrar los datos")
	}
	return id, nil
}

// Admin panel (Gestor de Garantías) queries

// escapeLike escapes ILIKE wildcards in user-provided search terms.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

const asusRegistrationsFilterSQL = `
FROM asus_registrations r
JOIN asus_serials s ON s.id = r.serial_id
WHERE ($1 = '' OR r.dni ILIKE '%' || $1 || '%'
	OR r.name ILIKE '%' || $1 || '%'
	OR s.serial_number ILIKE '%' || $1 || '%')
AND ($2 = '' OR r.status::text = $2)`

// CountRegistrations returns how many registrations match the filter.
func (as Asus) CountRegistrations(f asus.RegistrationFilter) (int, error) {
	var n int
	err := as.db.QueryRow(context.Background(),
		"SELECT COUNT(*)"+asusRegistrationsFilterSQL,
		escapeLike(f.Query), string(f.Status)).Scan(&n)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar los registros")
	}
	return n, nil
}

func scanRegistration(row pgx.CollectableRow) (asus.Registration, error) {
	var reg asus.Registration
	err := row.Scan(&reg.Id, &reg.Name, &reg.DNI, &reg.Phone, &reg.Email,
		&reg.SerialNumber, &reg.ReceiptFilename, &reg.Status, &reg.CreatedAt, &reg.UpdatedAt)
	return reg, err
}

// ListRegistrations returns a page of registrations matching the filter,
// newest first.
func (as Asus) ListRegistrations(f asus.RegistrationFilter, limit int, offset int) ([]asus.Registration, error) {
	rows, err := as.db.Query(context.Background(), `
SELECT r.id, r.name, r.dni, r.phone, r.email, s.serial_number, r.receipt_filename, r.status, r.created_at, r.updated_at`+
		asusRegistrationsFilterSQL+`
ORDER BY r.created_at DESC
LIMIT $3 OFFSET $4`, escapeLike(f.Query), string(f.Status), limit, offset)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar los registros")
	}
	defer rows.Close()

	regs, err := pgx.CollectRows(rows, scanRegistration)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar los registros")
	}
	return regs, nil
}

func (as Asus) GetRegistration(id uuid.UUID) (asus.Registration, error) {
	rows, err := as.db.Query(context.Background(), `
SELECT r.id, r.name, r.dni, r.phone, r.email, s.serial_number, r.receipt_filename, r.status, r.created_at, r.updated_at
FROM asus_registrations r
JOIN asus_serials s ON s.id = r.serial_id
WHERE r.id = $1`, id)
	if err != nil {
		return asus.Registration{}, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar el registro")
	}
	reg, err := pgx.CollectOneRow(rows, scanRegistration)
	if errors.Is(err, pgx.ErrNoRows) {
		return asus.Registration{}, echo.NewHTTPError(http.StatusNotFound, "Registro no encontrado")
	}
	if err != nil {
		return asus.Registration{}, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar el registro")
	}
	return reg, nil
}

// UpdateRegistrationStatus changes the estado_tramite of a registration and
// returns the updated registration.
func (as Asus) UpdateRegistrationStatus(id uuid.UUID, status asus.RegistrationStatus) (asus.Registration, error) {
	tag, err := as.db.Exec(context.Background(), `
UPDATE asus_registrations
SET status = $2, updated_at = NOW()
WHERE id = $1`, id, string(status))
	if err != nil {
		return asus.Registration{}, echo.NewHTTPError(http.StatusInternalServerError, "Error al actualizar el estado")
	}
	if tag.RowsAffected() == 0 {
		return asus.Registration{}, echo.NewHTTPError(http.StatusNotFound, "Registro no encontrado")
	}
	return as.GetRegistration(id)
}

// WriteRegistrationsCSV streams every registration matching the filter as a
// CSV (UTF-8 with BOM so Excel renders accents correctly), newest first.
func (as Asus) WriteRegistrationsCSV(w io.Writer, f asus.RegistrationFilter) error {
	rows, err := as.db.Query(context.Background(), `
SELECT r.id, r.name, r.dni, r.phone, r.email, s.serial_number, r.receipt_filename, r.status, r.created_at, r.updated_at`+
		asusRegistrationsFilterSQL+`
ORDER BY r.created_at DESC`, escapeLike(f.Query), string(f.Status))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar los registros")
	}
	defer rows.Close()

	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"Fecha de registro", "Nombre completo", "DNI",
		"Celular", "Correo", "Número de serie", "Estado", "Última actualización"}); err != nil {
		return err
	}
	loc, _ := time.LoadLocation("America/Lima")
	for rows.Next() {
		reg, err := scanRegistration(rows)
		if err != nil {
			return err
		}
		if err := cw.Write([]string{
			reg.CreatedAt.In(loc).Format(time.DateTime),
			reg.Name,
			reg.DNI,
			reg.Phone,
			reg.Email,
			reg.SerialNumber,
			string(reg.Status),
			reg.UpdatedAt.In(loc).Format(time.DateTime),
		}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// ReceiptPath resolves a stored receipt filename to its path inside the
// private uploads directory.
func (as Asus) ReceiptPath(filename string) string {
	return filepath.Join(config.ASUS_RECEIPTS_SAVEDIR, filepath.Base(filename))
}

// CountSerials returns how many authorized serials match the search term.
func (as Asus) CountSerials(query string) (int, error) {
	var n int
	err := as.db.QueryRow(context.Background(), `
SELECT COUNT(*)
FROM asus_serials
WHERE ($1 = '' OR serial_number ILIKE '%' || $1 || '%')`, escapeLike(query)).Scan(&n)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar las series")
	}
	return n, nil
}

// ListSerials returns a page of authorized serials matching the search term,
// newest first, marking the ones already used by a registration.
func (as Asus) ListSerials(query string, limit int, offset int) ([]asus.Serial, error) {
	rows, err := as.db.Query(context.Background(), `
SELECT s.id, s.serial_number, EXISTS (SELECT 1 FROM asus_registrations r WHERE r.serial_id = s.id), s.auto_added, s.created_at
FROM asus_serials s
WHERE ($1 = '' OR s.serial_number ILIKE '%' || $1 || '%')
ORDER BY s.created_at DESC, s.id DESC
LIMIT $2 OFFSET $3`, escapeLike(query), limit, offset)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar las series")
	}
	defer rows.Close()

	serials, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (asus.Serial, error) {
		var s asus.Serial
		err := row.Scan(&s.Id, &s.SerialNumber, &s.Registered, &s.AutoAdded, &s.CreatedAt)
		return s, err
	})
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "Error al consultar las series")
	}
	return serials, nil
}

// InsertSerials inserts already-normalized serial numbers, skipping the ones
// that exist. It returns how many were actually inserted.
func (as Asus) InsertSerials(sns []string) (int, error) {
	if len(sns) == 0 {
		return 0, nil
	}
	tag, err := as.db.Exec(context.Background(), `
INSERT INTO asus_serials (serial_number)
SELECT unnest($1::text[])
ON CONFLICT (serial_number) DO NOTHING`, sns)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusInternalServerError, "Error al guardar las series")
	}
	return int(tag.RowsAffected()), nil
}
