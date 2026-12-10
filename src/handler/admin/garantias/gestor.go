package garantias

import (
	"alc/handler/util"
	"alc/model/auth"
	"alc/view/admin/garantias"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

// GET "/admin/garantias/gestores"
func (h *Handler) HandleGestoresShow(c echo.Context) error {
	users, err := h.AuthService.GetUsersByRole(auth.GarantiasRole)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.GestoresShow(users))
}

// POST "/admin/garantias/gestores"
func (h *Handler) HandleGestorInsertion(c echo.Context) error {
	// Bind
	var u auth.User
	if err := c.Bind(&u); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Formato inválido")
	}

	// Trim name and email
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	u.Name = strings.TrimSpace(u.Name)

	// Validate
	address, err := mail.ParseAddress(u.Email)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Email inválido")
	}
	u.Email = address.Address

	if len(u.Password) < 8 {
		return echo.NewHTTPError(http.StatusBadRequest, "Contraseña muy corta (mínimo 8 caracteres)")
	}

	if len(u.Password) > 72 {
		return echo.NewHTTPError(http.StatusBadRequest, "Contraseña muy larga (máximo 72 caracteres)")
	}

	if !(0 < len(u.Name) && len(u.Name) <= 200) {
		return echo.NewHTTPError(http.StatusBadRequest, "Nombre inválido")
	}

	// Hash password
	hpass, err := bcrypt.GenerateFromPassword([]byte(u.Password), 14)
	if err != nil {
		c.Logger().Error(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Error desconocido")
	}

	// Save user
	if err := h.AuthService.InsertUserWithRole(u, hpass, auth.GarantiasRole); err != nil {
		return err
	}

	// Get updated users
	users, err := h.AuthService.GetUsersByRole(auth.GarantiasRole)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.GestoresTable(users))
}

// DELETE "/admin/garantias/gestores/:userId"
func (h *Handler) HandleGestorDeletion(c echo.Context) error {
	userId, err := uuid.FromString(c.Param("userId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Id de usuario inválido")
	}

	// Only delete users holding the GARANTIAS role through this panel
	user, err := h.AuthService.GetUser(userId)
	if err != nil {
		return err
	}
	if user.Role != auth.GarantiasRole {
		return echo.NewHTTPError(http.StatusBadRequest, "El usuario no es un gestor de garantías")
	}

	if err := h.AuthService.DeleteUser(userId); err != nil {
		return err
	}

	// Get updated users
	users, err := h.AuthService.GetUsersByRole(auth.GarantiasRole)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.GestoresTable(users))
}

// GET "/admin/garantias/gestores/insert"
func (h *Handler) HandleGestorInsertionFormShow(c echo.Context) error {
	return util.Render(c, http.StatusOK, garantias.GestorInsertionForm())
}

// GET "/admin/garantias/gestores/:userId/delete"
func (h *Handler) HandleGestorDeletionFormShow(c echo.Context) error {
	userId, err := uuid.FromString(c.Param("userId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Id de usuario inválido")
	}
	user, err := h.AuthService.GetUser(userId)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.GestorDeletionForm(user))
}
