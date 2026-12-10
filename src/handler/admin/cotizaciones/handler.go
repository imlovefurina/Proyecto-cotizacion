package cotizaciones

import (
	"alc/model/auth"
	cotauth "alc/module/cotizaciones/auth"
	cothandler "alc/module/cotizaciones/handler"
	"alc/service"
	cotview "alc/view/admin/cotizaciones"
	"context"
	"net/http"

	"github.com/a-h/templ"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

// UserDirectoryAdapter conecta los usuarios reales de Team Support con el módulo de Cotizaciones.
type UserDirectoryAdapter struct {
	DB          *pgxpool.Pool
	AuthService service.Auth
}

func (a UserDirectoryAdapter) ListCotizacionesUsers(c echo.Context) ([]cothandler.HostUser, error) {
	rows, err := a.DB.Query(c.Request().Context(), `SELECT user_id, name, email FROM users ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []cothandler.HostUser
	for rows.Next() {
		var id uuid.UUID
		var name, email string
		if err := rows.Scan(&id, &name, &email); err != nil {
			return nil, err
		}
		out = append(out, cothandler.HostUser{
			ID:     id.String(),
			Name:   name,
			Email:  email,
			Active: true,
		})
	}
	return out, rows.Err()
}

func (a UserDirectoryAdapter) GetCotizacionesUser(c echo.Context, id string) (cothandler.HostUser, error) {
	uid, err := uuid.FromString(id)
	if err != nil {
		return cothandler.HostUser{}, echo.NewHTTPError(http.StatusBadRequest, "ID de usuario inválido")
	}
	u, err := a.AuthService.GetUser(uid)
	if err != nil {
		return cothandler.HostUser{}, err
	}
	return cothandler.HostUser{
		ID:     u.Id.String(),
		Name:   u.Name,
		Email:  u.Email,
		Active: true,
	}, nil
}

// IdentityExtractor extrae el usuario autenticado de Team Support desde el contexto Echo.
// Si es ADMIN global y aún no tiene registro explícito en cotizaciones.user_permissions,
// se le concede acceso Administrador automáticamente.
func IdentityExtractor(db *pgxpool.Pool) cotauth.Resolver {
	baseResolver := cotauth.PermissionResolver(db, func(c echo.Context) (string, string, string, bool) {
		u, ok := auth.GetUser(c.Request().Context())
		if !ok || u.Id == uuid.Nil {
			return "", "", "", false
		}
		return u.Id.String(), u.Name, u.Email, true
	})

	return func(c echo.Context) (cotauth.Principal, bool) {
		if p, ok := baseResolver(c); ok {
			return p, true
		}
		u, ok := auth.GetUser(c.Request().Context())
		if !ok || u.Id == uuid.Nil {
			return cotauth.Principal{}, false
		}
		if u.Role == auth.AdminRole {
			return cotauth.Principal{
				ID:         u.Id.String(),
				Name:       u.Name,
				Email:      u.Email,
				ModuleRole: "Administrador",
			}, true
		}
		return cotauth.Principal{}, false
	}
}

type PageHandler struct {
	Resolve cotauth.Resolver
}

func (h PageHandler) renderPage(c echo.Context, build func(nombre, rol string) templ.Component) error {
	p, ok := h.Resolve(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/login?to=/admin/cotizaciones")
	}
	c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
	return build(p.Name, p.ModuleRole).Render(context.Background(), c.Response().Writer)
}

func (h PageHandler) HandleCotizacionesPage(c echo.Context) error {
	return h.renderPage(c, cotview.CotizacionesPage)
}

func (h PageHandler) HandleProductosPage(c echo.Context) error {
	return h.renderPage(c, cotview.ProductosPage)
}

func (h PageHandler) HandleUsuariosPage(c echo.Context) error {
	return h.renderPage(c, cotview.UsuariosPage)
}
