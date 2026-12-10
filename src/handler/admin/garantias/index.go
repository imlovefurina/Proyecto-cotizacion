package garantias

import (
	"alc/handler/util"
	"alc/model/asus"
	"alc/view/admin/garantias"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

// PageSize is the number of rows per page in the panel listings. It lives in
// the view package because the pagination controls also need it.
const PageSize = garantias.PageSize

// parseRegistrationFilter reads the search/filter/page query params shared by
// the listing, the table partial and the CSV export.
func parseRegistrationFilter(c echo.Context) (asus.RegistrationFilter, int) {
	var f asus.RegistrationFilter
	f.Query = strings.TrimSpace(c.QueryParam("q"))
	if status := asus.RegistrationStatus(c.QueryParam("estado")); status.Valid() {
		f.Status = status
	}
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil || page < 1 {
		page = 1
	}
	return f, page
}

// GET "/admin/garantias"
func (h *Handler) HandleIndexShow(c echo.Context) error {
	f, page := parseRegistrationFilter(c)
	total, err := h.AsusService.CountRegistrations(f)
	if err != nil {
		return err
	}
	regs, err := h.AsusService.ListRegistrations(f, PageSize, (page-1)*PageSize)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.Show(regs, total, f, page))
}

// GET "/admin/garantias/registros" (htmx partial: table only)
func (h *Handler) HandleRegistrationsShow(c echo.Context) error {
	f, page := parseRegistrationFilter(c)
	total, err := h.AsusService.CountRegistrations(f)
	if err != nil {
		return err
	}
	regs, err := h.AsusService.ListRegistrations(f, PageSize, (page-1)*PageSize)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.Table(regs, total, f, page))
}

// GET "/admin/garantias/registros/export"
func (h *Handler) HandleRegistrationsExport(c echo.Context) error {
	f, _ := parseRegistrationFilter(c)

	c.Response().Header().Set(echo.HeaderContentType, "text/csv; charset=utf-8")
	c.Response().Header().Set(echo.HeaderContentDisposition, "attachment; filename=\"registros_garantia_asus.csv\"")
	return h.AsusService.WriteRegistrationsCSV(c.Response().Writer, f)
}

// GET "/admin/garantias/registros/:id"
func (h *Handler) HandleRegistrationShow(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Id de registro inválido")
	}
	reg, err := h.AsusService.GetRegistration(id)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.Detail(reg))
}

// PUT "/admin/garantias/registros/:id/estado"
func (h *Handler) HandleRegistrationStatusUpdate(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Id de registro inválido")
	}
	status := asus.RegistrationStatus(c.FormValue("Status"))
	if !status.Valid() {
		return echo.NewHTTPError(http.StatusBadRequest, "Estado inválido")
	}
	reg, err := h.AsusService.UpdateRegistrationStatus(id, status)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.Row(reg))
}

// GET "/admin/garantias/registros/:id/comprobante"
// Serves the receipt from the private uploads directory; this is the only
// way to access it. "?download=1" forces a file download.
func (h *Handler) HandleReceiptShow(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Id de registro inválido")
	}
	reg, err := h.AsusService.GetRegistration(id)
	if err != nil {
		return err
	}

	path := h.AsusService.ReceiptPath(reg.ReceiptFilename)
	if _, err := os.Stat(path); err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "No se encontró el archivo del comprobante")
	}
	name := fmt.Sprintf("comprobante_%s%s", reg.DNI, strings.ToLower(filepath.Ext(path)))
	if c.QueryParam("download") != "" {
		return c.Attachment(path, name)
	}
	return c.Inline(path, name)
}
