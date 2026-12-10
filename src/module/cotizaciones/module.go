package cotizaciones

import (
	"alc/module/cotizaciones/auth"
	"alc/module/cotizaciones/handler"
	"alc/module/cotizaciones/repository"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

// Register monta API protegida por la sesión existente de Team Support.
// Use RegisterWithDirectory para habilitar la pantalla de permisos con usuarios reales.
func Register(g *echo.Group, db *pgxpool.Pool, resolve auth.Resolver) {
	register(g, db, resolve, nil)
}
func RegisterWithDirectory(g *echo.Group, db *pgxpool.Pool, resolve auth.Resolver, users handler.UserDirectory) {
	register(g, db, resolve, users)
}
func register(g *echo.Group, db *pgxpool.Pool, resolve auth.Resolver, users handler.UserDirectory) {
	repo := repository.New(db)
	var h *handler.Handler
	if users == nil {
		h = handler.New(repo)
	} else {
		h = handler.NewWithUsers(repo, users)
	}
	protected := g.Group("", auth.Middleware(resolve))
	h.Register(protected)
}
