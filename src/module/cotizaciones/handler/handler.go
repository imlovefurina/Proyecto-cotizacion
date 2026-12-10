package handler

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"alc/module/cotizaciones/auth"
	"alc/module/cotizaciones/repository"
	"alc/module/cotizaciones/service"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

type HostUser struct {
	ID, Name, Email string
	Active          bool
}
type UserDirectory interface {
	ListCotizacionesUsers(c echo.Context) ([]HostUser, error)
	GetCotizacionesUser(c echo.Context, id string) (HostUser, error)
}
type Handler struct {
	repo  *repository.Repository
	users UserDirectory
}

func New(r *repository.Repository) *Handler { return &Handler{repo: r} }
func NewWithUsers(r *repository.Repository, users UserDirectory) *Handler {
	return &Handler{repo: r, users: users}
}
func (h *Handler) Register(g *echo.Group) {
	g.GET("/health", h.health)
	g.GET("/cotizaciones", h.listQuotes)
	g.GET("/cotizaciones/:id", h.getQuote)
	g.POST("/cotizaciones", h.createQuote)
	g.PUT("/cotizaciones/:id", h.updateQuote)
	g.PUT("/cotizaciones/:id/estado", h.changeState)
	g.GET("/cotizaciones/:id/historial", h.history)
	g.DELETE("/cotizaciones/:id", h.deleteQuote)
	g.GET("/productos", h.listProducts)
	g.GET("/productos/:id", h.getProduct)
	g.POST("/productos", h.createProduct)
	g.PUT("/productos/:id", h.updateProduct)
	g.PUT("/productos/:id/precio", h.changePrice)
	g.PUT("/productos/:id/estado", h.changeProductState)
	g.GET("/categorias", h.listCategories)
	g.GET("/categorias/:id", h.getCategory)
	g.POST("/categorias", h.createCategory)
	g.PUT("/categorias/:id", h.updateCategory)
	g.PUT("/categorias/:id/estado", h.changeCategoryState)
	g.GET("/clientes", h.listClients)
	g.GET("/clientes/:id", h.getClient)
	g.POST("/clientes", h.createClient)
	g.PUT("/clientes/:id", h.updateClient)
	g.PUT("/clientes/:id/estado", h.changeClientState)
	g.GET("/usuarios/fragmento", h.usersFragment)
	g.PUT("/usuarios/:id/permiso", h.setUserPermission)
}
func (h *Handler) health(c echo.Context) error {
	return c.JSON(200, map[string]string{"modulo": "cotizaciones", "estado": "ok"})
}
func id(c echo.Context) (int, error) { return strconv.Atoi(c.Param("id")) }
func fail(c echo.Context, e error) error {
	if e == pgx.ErrNoRows {
		return c.JSON(404, map[string]string{"mensaje": "Registro no encontrado"})
	}
	return c.JSON(400, map[string]string{"mensaje": e.Error()})
}
func (h *Handler) listQuotes(c echo.Context) error {
	p := auth.Current(c)
	xs, e := h.repo.ListQuotes(c.Request().Context(), p.ID, p.ModuleRole, c.QueryParam("buscar"), c.QueryParam("estado"))
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, xs)
}
func (h *Handler) getQuote(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	x, e := h.repo.GetQuote(c.Request().Context(), n, p.ID, p.ModuleRole)
	if e != nil {
		return fail(c, e)
	}
	if x.ID == 0 {
		return c.NoContent(404)
	}
	return c.JSON(200, x)
}
func (h *Handler) createQuote(c echo.Context) error {
	var in repository.QuoteInput
	if e := c.Bind(&in); e != nil {
		return fail(c, e)
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	p := auth.Current(c)
	if e := service.ValidateQuoteInput(in, time.Now()); e != nil {
		return fail(c, e)
	}
	n, e := h.repo.CreateQuote(c.Request().Context(), in, p.ID, p.ModuleRole)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(201, map[string]any{"mensaje": "Cotización registrada correctamente", "cotizacionId": n})
}
func (h *Handler) updateQuote(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var in repository.QuoteInput
	if e = c.Bind(&in); e != nil {
		return fail(c, e)
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if e = service.ValidateQuoteInput(in, time.Now()); e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	q, e := h.repo.GetQuote(c.Request().Context(), n, p.ID, p.ModuleRole)
	if e != nil {
		return fail(c, e)
	}
	if !q.CanEdit {
		return c.JSON(409, map[string]string{"mensaje": "Solo se pueden editar cotizaciones en estado Borrador o Enviada"})
	}
	tx, e := h.repo.DB.Begin(c.Request().Context())
	if e != nil {
		return fail(c, e)
	}
	defer tx.Rollback(c.Request().Context())
	// Editar una cotización no debe modificar la ficha maestra del cliente.
	// Los datos del cliente se administran desde el módulo de clientes.
	var subtotal float64
	for _, l := range in.Lines {
		subtotal += l.Quantity*l.UnitPrice - l.Discount
	}
	subtotal = round(subtotal)
	base := subtotal - in.Discount
	if base < 0 {
		return fail(c, fmt.Errorf("descuento supera el subtotal"))
	}
	tax := round(base * in.TaxRate / 100)
	_, e = tx.Exec(c.Request().Context(), `UPDATE cotizaciones.quotes SET code=$2,due_date=$3,currency=$4,subtotal=$5,discount=$6,tax_rate=$7,tax=$8,total=$9,notes=NULLIF($10,''),updated_at=now() WHERE id=$1`, n, in.Code, in.DueDate, in.Currency, subtotal, in.Discount, in.TaxRate, tax, round(base+tax), in.Notes)
	if e != nil {
		return fail(c, e)
	}
	_, e = tx.Exec(c.Request().Context(), `DELETE FROM cotizaciones.quote_lines WHERE quote_id=$1`, n)
	if e != nil {
		return fail(c, e)
	}
	for _, l := range in.Lines {
		_, e = tx.Exec(c.Request().Context(), `INSERT INTO cotizaciones.quote_lines(quote_id,product_id,product_name,description,quantity,unit_price,discount,subtotal) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, n, l.ProductID, l.ProductName, l.Description, l.Quantity, l.UnitPrice, l.Discount, round(l.Quantity*l.UnitPrice-l.Discount))
		if e != nil {
			return fail(c, e)
		}
	}
	_, e = tx.Exec(c.Request().Context(), `UPDATE cotizaciones.quotes SET updated_at=now() WHERE id=$1`, n)
	if e != nil {
		return fail(c, e)
	}
	if e = tx.Commit(c.Request().Context()); e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"mensaje": "Cotización actualizada"})
}
func round(v float64) float64 { return service.RoundMoney(v) }
func (h *Handler) changeState(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var in struct {
		State  string `json:"estado"`
		Reason string `json:"motivo"`
		Due    string `json:"fechaVencimiento"`
	}
	if e = c.Bind(&in); e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	e = h.repo.ChangeQuoteState(c.Request().Context(), n, p.ID, p.ModuleRole, in.State, in.Reason, in.Due)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"mensaje": "Estado actualizado"})
}
func (h *Handler) history(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	if _, e = h.repo.GetQuote(c.Request().Context(), n, p.ID, p.ModuleRole); e != nil {
		return fail(c, e)
	}
	xs, e := h.repo.History(c.Request().Context(), n)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, xs)
}
func (h *Handler) deleteQuote(c echo.Context) error {
	return c.JSON(409, map[string]string{"mensaje": "La eliminación física está deshabilitada; use el flujo de anulación para conservar trazabilidad"})
}
func (h *Handler) listProducts(c echo.Context) error {
	var a *bool
	if c.QueryParam("activo") != "" {
		v := c.QueryParam("activo") == "true"
		a = &v
	}
	cat, _ := strconv.Atoi(c.QueryParam("categoriaId"))
	xs, e := h.repo.ListProducts(c.Request().Context(), c.QueryParam("buscar"), cat, a)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, xs)
}
func (h *Handler) getProduct(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x repository.Product
	e = h.repo.DB.QueryRow(c.Request().Context(), `SELECT p.id,p.category_id,COALESCE(c.name,''),p.code,p.name,p.description,p.unit,p.reference_price,p.currency,p.active,p.created_at FROM cotizaciones.products p LEFT JOIN cotizaciones.categories c ON c.id=p.category_id WHERE p.id=$1`, n).Scan(&x.ID, &x.CategoryID, &x.CategoryName, &x.Code, &x.Name, &x.Description, &x.Unit, &x.Price, &x.Currency, &x.Active, &x.CreatedAt)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, x)
}
func (h *Handler) createProduct(c echo.Context) error {
	if !auth.IsAdmin(auth.Current(c)) {
		return c.NoContent(403)
	}
	var x struct {
		CategoryID  *int    `json:"categoriaId"`
		Code        string  `json:"codigo"`
		Name        string  `json:"nombre"`
		Description string  `json:"descripcion"`
		Unit        string  `json:"unidadMedida"`
		Currency    string  `json:"moneda"`
		Price       float64 `json:"precioReferencial"`
	}
	if e := c.Bind(&x); e != nil {
		return fail(c, e)
	}
	var n int
	e := h.repo.DB.QueryRow(c.Request().Context(), `INSERT INTO cotizaciones.products(category_id,code,name,description,unit,reference_price,currency,active) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,true) RETURNING id`, x.CategoryID, x.Code, x.Name, x.Description, or(x.Unit, "Unidad"), x.Price, or(x.Currency, "PEN")).Scan(&n)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(201, map[string]any{"productoId": n, "codigo": x.Code})
}
func (h *Handler) updateProduct(c echo.Context) error {
	if !auth.IsAdmin(auth.Current(c)) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		CategoryID  *int    `json:"categoriaId"`
		Code        string  `json:"codigo"`
		Name        string  `json:"nombre"`
		Description string  `json:"descripcion"`
		Unit        string  `json:"unidadMedida"`
		Price       float64 `json:"precioReferencial"`
		Currency    string  `json:"moneda"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.products SET category_id=$2,code=$3,name=$4,description=NULLIF($5,''),unit=$6,reference_price=$7,currency=$8 WHERE id=$1`, n, x.CategoryID, x.Code, x.Name, x.Description, or(x.Unit, "Unidad"), x.Price, x.Currency)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"codigo": x.Code})
}
func (h *Handler) changePrice(c echo.Context) error {
	p := auth.Current(c)
	if !auth.IsAdmin(p) && !auth.IsAccounting(p) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		Price float64 `json:"precioReferencial"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	var old float64
	var code, currency string
	e = h.repo.DB.QueryRow(c.Request().Context(), `SELECT code,currency,reference_price FROM cotizaciones.products WHERE id=$1`, n).Scan(&code, &currency, &old)
	if e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.products SET reference_price=$2 WHERE id=$1`, n, x.Price)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]any{"codigo": code, "moneda": currency, "precioAnterior": old, "precioNuevo": x.Price})
}

func (h *Handler) changeProductState(c echo.Context) error {
	if !auth.IsAdmin(auth.Current(c)) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		Active bool `json:"activo"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.products SET active=$2 WHERE id=$1`, n, x.Active)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"mensaje": "Estado de producto actualizado"})
}
func (h *Handler) listCategories(c echo.Context) error {
	var a *bool
	if c.QueryParam("activo") != "" {
		v := c.QueryParam("activo") == "true"
		a = &v
	}
	xs, e := h.repo.ListCategories(c.Request().Context(), c.QueryParam("buscar"), a)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]any{"total": len(xs), "categorias": xs})
}
func (h *Handler) getCategory(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	xs, e := h.repo.ListCategories(c.Request().Context(), "", nil)
	if e != nil {
		return fail(c, e)
	}
	for _, x := range xs {
		if x.ID == n {
			return c.JSON(200, x)
		}
	}
	return c.NoContent(404)
}
func (h *Handler) createCategory(c echo.Context) error {
	p := auth.Current(c)
	if !auth.IsAdmin(p) && !auth.IsAccounting(p) {
		return c.NoContent(403)
	}
	var x struct{ Name, Description string }
	if e := c.Bind(&x); e != nil {
		return fail(c, e)
	}
	var n int
	e := h.repo.DB.QueryRow(c.Request().Context(), `INSERT INTO cotizaciones.categories(name,description,active) VALUES($1,NULLIF($2,''),true) RETURNING id`, strings.TrimSpace(x.Name), x.Description).Scan(&n)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(201, map[string]any{"categoriaId": n, "nombre": x.Name, "activo": true})
}
func (h *Handler) updateCategory(c echo.Context) error {
	p := auth.Current(c)
	if !auth.IsAdmin(p) && !auth.IsAccounting(p) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		Name        string `json:"nombre"`
		Description string `json:"descripcion"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.categories SET name=$2,description=NULLIF($3,'') WHERE id=$1`, n, x.Name, x.Description)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"nombre": x.Name})
}
func (h *Handler) changeCategoryState(c echo.Context) error {
	p := auth.Current(c)
	if !auth.IsAdmin(p) && !auth.IsAccounting(p) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		Active bool `json:"activo"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.categories SET active=$2 WHERE id=$1`, n, x.Active)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"mensaje": "Estado de categoría actualizado"})
}
func (h *Handler) listClients(c echo.Context) error {
	p := auth.Current(c)
	all := auth.CanSeeAll(p)
	rows, e := h.repo.DB.Query(c.Request().Context(), `SELECT id,document_type,document_number,business_name,contact_name,email,phone,address,active,registered_by FROM cotizaciones.clients WHERE ($1 OR registered_by=$2) AND ($3='' OR business_name ILIKE '%'||$3||'%' OR document_number ILIKE '%'||$3||'%') ORDER BY business_name`, all, p.ID, c.QueryParam("buscar"))
	if e != nil {
		return fail(c, e)
	}
	defer rows.Close()
	out := []repository.Client{}
	for rows.Next() {
		var x repository.Client
		if e = rows.Scan(&x.ID, &x.DocType, &x.DocNumber, &x.BusinessName, &x.Contact, &x.Email, &x.Phone, &x.Address, &x.Active, &x.RegisteredBy); e != nil {
			return fail(c, e)
		}
		out = append(out, x)
	}
	return c.JSON(200, out)
}
func (h *Handler) getClient(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	var x repository.Client
	e = h.repo.DB.QueryRow(c.Request().Context(), `SELECT id,document_type,document_number,business_name,contact_name,email,phone,address,active,registered_by FROM cotizaciones.clients WHERE id=$1 AND ($2 OR registered_by=$3)`, n, auth.CanSeeAll(p), p.ID).Scan(&x.ID, &x.DocType, &x.DocNumber, &x.BusinessName, &x.Contact, &x.Email, &x.Phone, &x.Address, &x.Active, &x.RegisteredBy)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, x)
}
func (h *Handler) createClient(c echo.Context) error {
	var x repository.Client
	if e := c.Bind(&x); e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	e := h.repo.DB.QueryRow(c.Request().Context(), `INSERT INTO cotizaciones.clients(document_type,document_number,business_name,contact_name,email,phone,address,active,registered_by) VALUES($1,$2,$3,$4,$5,$6,$7,true,$8) RETURNING id`, x.DocType, x.DocNumber, x.BusinessName, x.Contact, x.Email, x.Phone, x.Address, p.ID).Scan(&x.ID)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(201, x)
}
func (h *Handler) updateClient(c echo.Context) error {
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x repository.Client
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	p := auth.Current(c)
	tag, e := h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.clients SET document_type=$2,document_number=$3,business_name=$4,contact_name=$5,email=$6,phone=$7,address=$8 WHERE id=$1 AND ($9 OR registered_by=$10)`, n, x.DocType, x.DocNumber, x.BusinessName, x.Contact, x.Email, x.Phone, x.Address, auth.CanSeeAll(p), p.ID)
	if e != nil {
		return fail(c, e)
	}
	if tag.RowsAffected() == 0 {
		return c.NoContent(404)
	}
	return c.JSON(200, map[string]string{"mensaje": "Cliente actualizado"})
}
func (h *Handler) changeClientState(c echo.Context) error {
	p := auth.Current(c)
	if !auth.CanSeeAll(p) {
		return c.NoContent(403)
	}
	n, e := id(c)
	if e != nil {
		return fail(c, e)
	}
	var x struct {
		Active bool `json:"activo"`
	}
	if e = c.Bind(&x); e != nil {
		return fail(c, e)
	}
	_, e = h.repo.DB.Exec(c.Request().Context(), `UPDATE cotizaciones.clients SET active=$2 WHERE id=$1`, n, x.Active)
	if e != nil {
		return fail(c, e)
	}
	return c.JSON(200, map[string]string{"mensaje": "Estado del cliente actualizado"})
}
func (h *Handler) usersFragment(c echo.Context) error {
	if !auth.IsAdmin(auth.Current(c)) {
		return c.NoContent(403)
	}
	if h.users == nil {
		return c.JSON(503, map[string]string{"mensaje": "Falta conectar el directorio de usuarios de Team Support"})
	}
	users, err := h.users.ListCotizacionesUsers(c)
	if err != nil {
		return fail(c, err)
	}
	rows, err := h.repo.DB.Query(c.Request().Context(), `SELECT user_id,module_role FROM cotizaciones.user_permissions`)
	if err != nil {
		return fail(c, err)
	}
	defer rows.Close()
	permissions := map[string]string{}
	for rows.Next() {
		var id, role string
		if err = rows.Scan(&id, &role); err != nil {
			return fail(c, err)
		}
		permissions[id] = role
	}
	var b strings.Builder
	for _, u := range users {
		b.WriteString(renderUserPermissionRow(u, permissions[u.ID]))
	}
	return c.HTML(200, b.String())
}
func disabled(v bool) string {
	if v {
		return "disabled"
	}
	return ""
}

func renderUserPermissionRow(u HostUser, role string) string {
	state := "Inactivo"
	if u.Active {
		state = "Activo"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<tr id="usuario-cotizaciones-%s"><td>%s</td><td>%s</td><td><select name="permiso" aria-label="Perfil Cotizaciones" %s hx-put="/admin/cotizaciones/api/usuarios/%s/permiso" hx-trigger="change" hx-target="#usuario-cotizaciones-%s" hx-swap="outerHTML" hx-include="this">`, html.EscapeString(u.ID), html.EscapeString(u.Name), html.EscapeString(u.Email), disabled(!u.Active), html.EscapeString(u.ID), html.EscapeString(u.ID))
	for _, r := range []string{"", "Administrador", "Contabilidad", "Vendedor"} {
		label := r
		if r == "" {
			label = "Sin acceso"
		}
		selected := ""
		if role == r {
			selected = " selected"
		}
		fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, r, selected, label)
	}
	fmt.Fprintf(&b, `</select></td><td>%s</td></tr>`, state)
	return b.String()
}

func (h *Handler) setUserPermission(c echo.Context) error {
	if !auth.IsAdmin(auth.Current(c)) {
		return c.NoContent(403)
	}
	uid := c.Param("id")
	if h.users == nil {
		return c.JSON(503, map[string]string{"mensaje": "Falta conectar el directorio de usuarios de Team Support"})
	}
	hostUser, lookupErr := h.users.GetCotizacionesUser(c, uid)
	if lookupErr != nil {
		return fail(c, lookupErr)
	}
	if !hostUser.Active {
		return c.JSON(409, map[string]string{"mensaje": "No se puede asignar acceso a un usuario inactivo de Team Support"})
	}
	var x struct {
		Permission string `form:"permiso"`
	}
	if e := c.Bind(&x); e != nil {
		return fail(c, e)
	}
	if x.Permission != "" && x.Permission != "Administrador" && x.Permission != "Contabilidad" && x.Permission != "Vendedor" {
		return c.JSON(400, map[string]string{"mensaje": "Permiso inválido"})
	}
	if x.Permission == "" {
		_, e := h.repo.DB.Exec(c.Request().Context(), `DELETE FROM cotizaciones.user_permissions WHERE user_id=$1`, uid)
		if e != nil {
			return fail(c, e)
		}
	} else {
		_, e := h.repo.DB.Exec(c.Request().Context(), `INSERT INTO cotizaciones.user_permissions(user_id,module_role) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET module_role=EXCLUDED.module_role,updated_at=now()`, uid, x.Permission)
		if e != nil {
			return fail(c, e)
		}
	}
	u, e := h.users.GetCotizacionesUser(c, uid)
	if e != nil {
		return fail(c, e)
	}
	return c.HTML(200, renderUserPermissionRow(u, x.Permission))
}
func or(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return v
}
