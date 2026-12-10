package asus

import (
	"time"

	"github.com/gofrs/uuid/v5"
)

type RegistrationStatus string

const (
	PendienteStatus  RegistrationStatus = "PENDIENTE"
	EnProcesoStatus  RegistrationStatus = "EN PROCESO"
	CompletadoStatus RegistrationStatus = "COMPLETADO"
	RechazadoStatus  RegistrationStatus = "RECHAZADO"
)

// RegistrationStatuses lists every estado_tramite in display order.
var RegistrationStatuses = []RegistrationStatus{
	PendienteStatus,
	EnProcesoStatus,
	CompletadoStatus,
	RechazadoStatus,
}

func (s RegistrationStatus) Valid() bool {
	switch s {
	case PendienteStatus, EnProcesoStatus, CompletadoStatus, RechazadoStatus:
		return true
	}
	return false
}

// SerialStatus is the result of validating a serial number against the
// preloaded list of authorized serials.
type SerialStatus int

const (
	SerialInvalid SerialStatus = iota
	SerialValid
	SerialRegistered
)

// Serial is an authorized serial number and whether a registration
// already used it.
type Serial struct {
	Id           int
	SerialNumber string
	Registered   bool
	// AutoAdded marks serials that were not on ASUS's authorized list but
	// were accepted through the public form while ASUS_SKIP_SERIAL_CHECK was
	// enabled. They are provisional until reconciled against the real list.
	AutoAdded bool
	CreatedAt time.Time
}

// RegistrationFilter narrows the admin panel listings of registrations.
type RegistrationFilter struct {
	Query  string             // matches DNI, name or serial number
	Status RegistrationStatus // empty = all statuses
}

type Registration struct {
	Id              uuid.UUID
	Name            string
	DNI             string
	Phone           string
	Email           string
	SerialNumber    string
	ReceiptFilename string
	Status          RegistrationStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
