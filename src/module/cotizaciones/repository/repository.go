package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ DB *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository               { return &Repository{DB: db} }
func (r *Repository) Ping(ctx context.Context) error { return r.DB.Ping(ctx) }

type Product struct {
	ID           int       `json:"productoId"`
	CategoryID   *int      `json:"categoriaId"`
	CategoryName string    `json:"categoriaNombre"`
	Code         string    `json:"codigo"`
	Name         string    `json:"nombre"`
	Description  *string   `json:"descripcion"`
	Unit         string    `json:"unidadMedida"`
	Price        float64   `json:"precioReferencial"`
	Currency     string    `json:"moneda"`
	Active       bool      `json:"activo"`
	CreatedAt    time.Time `json:"fechaRegistro"`
}
type Category struct {
	ID           int       `json:"categoriaId"`
	Name         string    `json:"nombre"`
	Description  *string   `json:"descripcion"`
	Active       bool      `json:"activo"`
	CreatedAt    time.Time `json:"fechaRegistro"`
	ProductCount int       `json:"cantidadProductos"`
}
type Client struct {
	ID           int     `json:"clienteId"`
	DocType      *string `json:"tipoDocumento"`
	DocNumber    *string `json:"numeroDocumento"`
	BusinessName string  `json:"razonSocial"`
	Contact      *string `json:"nombreContacto"`
	Email        *string `json:"correo"`
	Phone        *string `json:"telefono"`
	Address      *string `json:"direccion"`
	Active       bool    `json:"activo"`
	RegisteredBy string  `json:"usuarioRegistroId"`
}
type QuoteLine struct {
	ID          int     `json:"detalleId"`
	ProductID   *int    `json:"productoId"`
	ProductName string  `json:"nombreProducto"`
	Description *string `json:"descripcion"`
	Quantity    float64 `json:"cantidad"`
	UnitPrice   float64 `json:"precioUnitario"`
	Discount    float64 `json:"descuento"`
	Subtotal    float64 `json:"subtotal"`
}
type Quote struct {
	ID                 int         `json:"cotizacionId"`
	Code               string      `json:"codigo"`
	ClientID           int         `json:"clienteId"`
	SellerID           string      `json:"vendedorId"`
	DocType            *string     `json:"tipoDocumento"`
	DocNumber          *string     `json:"numeroDocumento"`
	BusinessName       string      `json:"razonSocial"`
	Contact            *string     `json:"nombreContacto"`
	Email              *string     `json:"correo"`
	Phone              *string     `json:"telefono"`
	Address            *string     `json:"direccion"`
	IssuedAt           time.Time   `json:"fechaEmision"`
	DueDate            string      `json:"fechaVencimiento"`
	Currency           string      `json:"moneda"`
	Subtotal           float64     `json:"subtotal"`
	Discount           float64     `json:"descuento"`
	TaxRate            float64     `json:"porcentajeIgv"`
	Tax                float64     `json:"igv"`
	Total              float64     `json:"total"`
	State              string      `json:"estado"`
	Notes              *string     `json:"observaciones"`
	CancellationReason *string     `json:"motivoAnulacion"`
	RejectionReason    *string     `json:"motivoRechazo"`
	CanEdit            bool        `json:"puedeEditar"`
	Allowed            []string    `json:"transicionesPermitidas"`
	Lines              []QuoteLine `json:"detalles"`
}
type QuoteInput struct {
	Code         string      `json:"codigo"`
	DocNumber    string      `json:"numeroDocumento"`
	DocType      string      `json:"tipoDocumento"`
	BusinessName string      `json:"razonSocial"`
	Contact      string      `json:"nombreContacto"`
	Email        string      `json:"correo"`
	Phone        string      `json:"telefono"`
	Address      string      `json:"direccion"`
	DueDate      string      `json:"fechaVencimiento"`
	Currency     string      `json:"moneda"`
	Discount     float64     `json:"descuento"`
	TaxRate      float64     `json:"porcentajeIgv"`
	Notes        string      `json:"observaciones"`
	Lines        []QuoteLine `json:"detalles"`
}

func (r *Repository) ListProducts(ctx context.Context, search string, categoryID int, active *bool) ([]Product, error) {
	q := `SELECT p.id,p.category_id,COALESCE(c.name,''),p.code,p.name,p.description,p.unit,p.reference_price,p.currency,p.active,p.created_at FROM cotizaciones.products p LEFT JOIN cotizaciones.categories c ON c.id=p.category_id WHERE ($1='' OR p.code ILIKE '%'||$1||'%' OR p.name ILIKE '%'||$1||'%') AND ($2=0 OR p.category_id=$2) AND ($3::boolean IS NULL OR p.active=$3) ORDER BY p.name`
	rows, err := r.DB.Query(ctx, q, search, categoryID, active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		var x Product
		if err = rows.Scan(&x.ID, &x.CategoryID, &x.CategoryName, &x.Code, &x.Name, &x.Description, &x.Unit, &x.Price, &x.Currency, &x.Active, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (r *Repository) ListCategories(ctx context.Context, search string, active *bool) ([]Category, error) {
	rows, err := r.DB.Query(ctx, `SELECT c.id,c.name,c.description,c.active,c.created_at,count(p.id) FROM cotizaciones.categories c LEFT JOIN cotizaciones.products p ON p.category_id=c.id WHERE ($1='' OR c.name ILIKE '%'||$1||'%' OR COALESCE(c.description,'') ILIKE '%'||$1||'%') AND ($2::boolean IS NULL OR c.active=$2) GROUP BY c.id ORDER BY c.name`, search, active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var x Category
		if err = rows.Scan(&x.ID, &x.Name, &x.Description, &x.Active, &x.CreatedAt, &x.ProductCount); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (r *Repository) ListQuotes(ctx context.Context, userID, role, search, state string) ([]Quote, error) {
	q := `SELECT q.id,q.code,q.client_id,q.seller_id,c.document_type,c.document_number,c.business_name,c.contact_name,c.email,c.phone,c.address,q.issued_at,q.due_date::text,q.currency,q.subtotal,q.discount,q.tax_rate,q.tax,q.total,q.state,q.notes,q.cancellation_reason,q.rejection_reason FROM cotizaciones.quotes q JOIN cotizaciones.clients c ON c.id=q.client_id WHERE ($1 OR q.seller_id=$2) AND ($3='' OR q.code ILIKE '%'||$3||'%' OR c.document_number ILIKE '%'||$3||'%' OR c.business_name ILIKE '%'||$3||'%') AND ($4='' OR q.state=$4) ORDER BY q.issued_at DESC`
	rows, err := r.DB.Query(ctx, q, role == "Administrador" || role == "Contabilidad", userID, search, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Quote{}
	for rows.Next() {
		var x Quote
		if err = rows.Scan(&x.ID, &x.Code, &x.ClientID, &x.SellerID, &x.DocType, &x.DocNumber, &x.BusinessName, &x.Contact, &x.Email, &x.Phone, &x.Address, &x.IssuedAt, &x.DueDate, &x.Currency, &x.Subtotal, &x.Discount, &x.TaxRate, &x.Tax, &x.Total, &x.State, &x.Notes, &x.CancellationReason, &x.RejectionReason); err != nil {
			return nil, err
		}
		x.CanEdit = x.State == "Borrador" || x.State == "Enviada"
		x.Allowed = transitions(x.State)
		out = append(out, x)
	}
	return out, rows.Err()
}
func transitions(s string) []string {
	switch s {
	case "Borrador":
		return []string{"Enviada", "Anulada"}
	case "Enviada":
		return []string{"Aceptada", "Rechazada", "Anulada"}
	case "Aceptada":
		return []string{"Anulada"}
	case "Vencida":
		return []string{"Enviada"}
	}
	return []string{}
}
func (r *Repository) GetQuote(ctx context.Context, id int, userID, role string) (Quote, error) {
	rows, err := r.ListQuotes(ctx, userID, role, "", "")
	if err != nil {
		return Quote{}, err
	}
	for _, q := range rows {
		if q.ID == id {
			var lines []QuoteLine
			lrows, e := r.DB.Query(ctx, `SELECT id,product_id,product_name,description,quantity,unit_price,discount,subtotal FROM cotizaciones.quote_lines WHERE quote_id=$1 ORDER BY id`, id)
			if e != nil {
				return Quote{}, e
			}
			defer lrows.Close()
			for lrows.Next() {
				var l QuoteLine
				if e = lrows.Scan(&l.ID, &l.ProductID, &l.ProductName, &l.Description, &l.Quantity, &l.UnitPrice, &l.Discount, &l.Subtotal); e != nil {
					return Quote{}, e
				}
				lines = append(lines, l)
			}
			q.Lines = lines
			return q, lrows.Err()
		}
	}
	return Quote{}, pgx.ErrNoRows
}
func (r *Repository) CreateQuote(ctx context.Context, p QuoteInput, userID, role string) (int, error) {
	if len(p.Lines) == 0 {
		return 0, fmt.Errorf("la cotización debe tener al menos un detalle")
	}
	if p.Currency != "PEN" && p.Currency != "USD" {
		return 0, fmt.Errorf("moneda no permitida")
	}
	_, dateErr := time.Parse("2006-01-02", p.DueDate)
	if dateErr != nil {
		return 0, fmt.Errorf("fecha de vencimiento inválida")
	}
	peru := time.FixedZone("America/Lima", -5*60*60)
	if p.DueDate < time.Now().In(peru).Format("2006-01-02") {
		return 0, fmt.Errorf("la fecha de vencimiento no puede ser anterior a hoy")
	}
	if strings.TrimSpace(p.DocNumber) == "" {
		return 0, fmt.Errorf("el número de documento del cliente es obligatorio")
	}
	if p.TaxRate < 0 || p.TaxRate > 100 || p.Discount < 0 {
		return 0, fmt.Errorf("descuento o IGV inválido")
	}
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var clientID int
	var clientActive bool
	var clientOwner string
	err = tx.QueryRow(ctx, `SELECT id,active,registered_by FROM cotizaciones.clients WHERE document_number=$1 FOR SHARE`, strings.TrimSpace(p.DocNumber)).Scan(&clientID, &clientActive, &clientOwner)
	if err == pgx.ErrNoRows {
		if strings.TrimSpace(p.BusinessName) == "" {
			return 0, fmt.Errorf("la razón social o nombre del cliente es obligatorio")
		}
		err = tx.QueryRow(ctx, `INSERT INTO cotizaciones.clients(document_type,document_number,business_name,contact_name,email,phone,address,active,registered_by) VALUES($1,$2,$3,$4,$5,$6,$7,true,$8) RETURNING id`, p.DocType, strings.TrimSpace(p.DocNumber), strings.TrimSpace(p.BusinessName), p.Contact, p.Email, p.Phone, p.Address, userID).Scan(&clientID)
		clientActive = true
		clientOwner = userID
	}
	if err != nil {
		return 0, err
	}
	if !clientActive {
		return 0, fmt.Errorf("el cliente está inactivo")
	}
	if role != "Administrador" && role != "Contabilidad" && clientOwner != userID {
		return 0, fmt.Errorf("no tienes permiso para utilizar este cliente")
	}
	var subtotal float64
	for i := range p.Lines {
		l := &p.Lines[i]
		if l.ProductID != nil {
			var categoryActive, productActive bool
			var productCurrency string
			err = tx.QueryRow(ctx, `SELECT p.name,p.description,p.reference_price,p.currency,p.active,COALESCE(c.active,true) FROM cotizaciones.products p LEFT JOIN cotizaciones.categories c ON c.id=p.category_id WHERE p.id=$1 FOR SHARE OF p`, *l.ProductID).Scan(&l.ProductName, &l.Description, &l.UnitPrice, &productCurrency, &productActive, &categoryActive)
			if err != nil {
				if err == pgx.ErrNoRows {
					return 0, fmt.Errorf("el producto seleccionado no existe")
				}
				return 0, err
			}
			if !productActive || !categoryActive {
				return 0, fmt.Errorf("el producto o su categoría está inactivo")
			}
			if productCurrency != p.Currency {
				return 0, fmt.Errorf("el producto %s tiene una moneda diferente a la cotización", l.ProductName)
			}
		} else if strings.TrimSpace(l.ProductName) == "" {
			return 0, fmt.Errorf("el concepto personalizado debe tener nombre")
		}
		if l.Quantity <= 0 || l.UnitPrice < 0 || l.Discount < 0 {
			return 0, fmt.Errorf("detalle con cantidad, precio o descuento inválido")
		}
		gross := round(l.Quantity * l.UnitPrice)
		if l.Discount > gross {
			return 0, fmt.Errorf("el descuento del detalle %s supera su importe", l.ProductName)
		}
		l.Subtotal = round(gross - l.Discount)
		subtotal += l.Subtotal
	}
	subtotal = round(subtotal)
	base := round(subtotal - p.Discount)
	if base < 0 {
		return 0, fmt.Errorf("el descuento supera el subtotal")
	}
	tax := round(base * p.TaxRate / 100)
	total := round(base + tax)
	code := strings.TrimSpace(p.Code)
	if code == "" {
		code = fmt.Sprintf("OT-GEN-%s", time.Now().Format("20060102150405"))
	}
	var id int
	err = tx.QueryRow(ctx, `INSERT INTO cotizaciones.quotes(code,client_id,seller_id,due_date,currency,subtotal,discount,tax_rate,tax,total,state,notes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'Borrador',NULLIF($11,'')) RETURNING id`, code, clientID, userID, p.DueDate, p.Currency, subtotal, p.Discount, p.TaxRate, tax, total, p.Notes).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, l := range p.Lines {
		_, err = tx.Exec(ctx, `INSERT INTO cotizaciones.quote_lines(quote_id,product_id,product_name,description,quantity,unit_price,discount,subtotal) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, l.ProductID, l.ProductName, l.Description, l.Quantity, l.UnitPrice, l.Discount, l.Subtotal)
		if err != nil {
			return 0, err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO cotizaciones.quote_history(quote_id,user_id,new_state,comment) VALUES($1,$2,'Borrador','Creación de cotización')`, id, userID)
	if err != nil {
		return 0, err
	}
	changes, _ := json.Marshal(map[string]any{"codigo": code, "clienteId": clientID, "estado": "Borrador", "moneda": p.Currency, "total": total})
	_, err = tx.Exec(ctx, `INSERT INTO cotizaciones.audit_log(user_id,entity,entity_id,action,changes) VALUES($1,'Cotizacion',$2,'Crear',$3::jsonb)`, userID, fmt.Sprintf("%d", id), string(changes))
	if err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}
func round(v float64) float64 { return math.Round(v*100) / 100 }
func (r *Repository) History(ctx context.Context, id int) ([]map[string]any, error) {
	rows, err := r.DB.Query(ctx, `SELECT h.id,h.user_id,h.previous_state,h.new_state,h.comment,h.changed_at FROM cotizaciones.quote_history h WHERE h.quote_id=$1 ORDER BY h.changed_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var i int
		var u string
		var old *string
		var n string
		var c *string
		var t time.Time
		if err = rows.Scan(&i, &u, &old, &n, &c, &t); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"historialId": i, "usuarioId": u, "estadoAnterior": old, "estadoNuevo": n, "comentario": c, "fechaCambio": t})
	}
	return out, rows.Err()
}
func (r *Repository) ChangeQuoteState(ctx context.Context, id int, userID, role, newState, reason, newDue string) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var old, seller string
	err = tx.QueryRow(ctx, `SELECT state,seller_id FROM cotizaciones.quotes WHERE id=$1 FOR UPDATE`, id).Scan(&old, &seller)
	if err != nil {
		return err
	}
	if role != "Administrador" && role != "Contabilidad" && seller != userID {
		return fmt.Errorf("no tienes permiso sobre esta cotización")
	}
	valid := false
	for _, s := range transitions(old) {
		if s == newState {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("transición de estado no permitida")
	}
	if newState == "Anulada" || newState == "Rechazada" {
		reason = strings.TrimSpace(reason)
		if len([]rune(reason)) < 10 || len([]rune(reason)) > 500 {
			return fmt.Errorf("el motivo debe tener entre 10 y 500 caracteres")
		}
	}
	if newDue != "" && !(old == "Vencida" && newState == "Enviada") {
		return fmt.Errorf("solo se puede cambiar la fecha al reactivar una cotización vencida")
	}
	if old == "Aceptada" && newState == "Anulada" && role != "Administrador" && role != "Contabilidad" {
		return fmt.Errorf("se requiere supervisión")
	}
	if old == "Vencida" && newState == "Enviada" && newDue == "" {
		return fmt.Errorf("la nueva fecha de vencimiento es obligatoria")
	}
	if newDue != "" {
		if _, parseErr := time.Parse("2006-01-02", newDue); parseErr != nil {
			return fmt.Errorf("nueva fecha de vencimiento inválida")
		}
		lima := time.FixedZone("America/Lima", -5*60*60)
		if newDue < time.Now().In(lima).Format("2006-01-02") {
			return fmt.Errorf("la nueva fecha de vencimiento no puede ser anterior a hoy")
		}
		_, err = tx.Exec(ctx, `UPDATE cotizaciones.quotes SET state=$2,due_date=$3,updated_at=now() WHERE id=$1`, id, newState, newDue)
	} else if newState == "Anulada" {
		_, err = tx.Exec(ctx, `UPDATE cotizaciones.quotes SET state=$2,cancellation_reason=$3,cancelled_at=now(),cancelled_by=$4,updated_at=now() WHERE id=$1`, id, newState, reason, userID)
	} else if newState == "Rechazada" {
		_, err = tx.Exec(ctx, `UPDATE cotizaciones.quotes SET state=$2,rejection_reason=$3,updated_at=now() WHERE id=$1`, id, newState, reason)
	} else {
		_, err = tx.Exec(ctx, `UPDATE cotizaciones.quotes SET state=$2,updated_at=now() WHERE id=$1`, id, newState)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO cotizaciones.quote_history(quote_id,user_id,previous_state,new_state,comment) VALUES($1,$2,$3,$4,NULLIF($5,''))`, id, userID, old, newState, reason)
	if err != nil {
		return err
	}
	changes, _ := json.Marshal(map[string]any{"estadoAnterior": old, "estadoNuevo": newState, "motivo": reason})
	_, err = tx.Exec(ctx, `INSERT INTO cotizaciones.audit_log(user_id,entity,entity_id,action,changes) VALUES($1,'Cotizacion',$2,'CambiarEstado',$3::jsonb)`, userID, id, string(changes))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (r *Repository) RawJSON(v any) ([]byte, error) { return json.Marshal(v) }
