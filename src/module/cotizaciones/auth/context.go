package auth

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

// Principal representa al usuario autenticado por Team Support. No crea sesiones ni roles globales.
type Principal struct {
	ID         string
	Name       string
	Email      string
	ModuleRole string // Administrador, Contabilidad o Vendedor
}

type Resolver func(echo.Context) (Principal, bool)

const principalKey = "cotizaciones.principal"

// Middleware conecta el módulo con la sesión existente. El adaptador de Team Support
// debe resolver su usuario autenticado y consultar su permiso Cotizaciones.
func Middleware(resolve Resolver) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			p, ok := resolve(c)
			if !ok || p.ID == "" {
				return echo.NewHTTPError(401, "Sesión no válida")
			}
			if p.ModuleRole != "Administrador" && p.ModuleRole != "Contabilidad" && p.ModuleRole != "Vendedor" {
				return echo.NewHTTPError(403, "No tienes acceso al módulo de Cotizaciones")
			}
			c.Set(principalKey, p)
			return next(c)
		}
	}
}
func Current(c echo.Context) Principal { p, _ := c.Get(principalKey).(Principal); return p }
func IsAdmin(p Principal) bool         { return p.ModuleRole == "Administrador" }
func IsAccounting(p Principal) bool    { return p.ModuleRole == "Contabilidad" }
func CanSeeAll(p Principal) bool       { return IsAdmin(p) || IsAccounting(p) }

// PermissionResolver evita duplicar la identidad de Team Support. El callback solo
// extrae ID/nombre/correo desde el usuario que ya dejó autenticado el middleware anfitrión.
// El rol del módulo se obtiene de cotizaciones.user_permissions, nunca del rol global.
func PermissionResolver(db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, identity func(echo.Context) (id, name, email string, authenticated bool)) Resolver {
	return func(c echo.Context) (Principal, bool) {
		id, name, email, ok := identity(c)
		if !ok || id == "" {
			return Principal{}, false
		}
		var role string
		err := db.QueryRow(c.Request().Context(), `SELECT module_role FROM cotizaciones.user_permissions WHERE user_id=$1`, id).Scan(&role)
		if err != nil {
			return Principal{}, false
		}
		return Principal{ID: id, Name: name, Email: email, ModuleRole: role}, true
	}
}
