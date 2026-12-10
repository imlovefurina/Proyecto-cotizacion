package garantias

import (
	"alc/handler/util"
	"alc/view/admin/garantias"
	"encoding/csv"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

// serialRegexp accepts normalized (uppercase, trimmed) serial numbers.
var serialRegexp = regexp.MustCompile(`^[A-Z0-9][A-Z0-9/-]{4,63}$`)

// serialHeaderNames are common CSV header labels skipped during import.
var serialHeaderNames = map[string]bool{
	"SERIE":           true,
	"SERIES":          true,
	"SERIAL":          true,
	"SN":              true,
	"S/N":             true,
	"SERIAL NUMBER":   true,
	"SERIAL_NUMBER":   true,
	"NUMERO DE SERIE": true,
	"NÚMERO DE SERIE": true,
}

func parseSerialsQuery(c echo.Context) (string, int) {
	query := strings.TrimSpace(c.QueryParam("q"))
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil || page < 1 {
		page = 1
	}
	return query, page
}

func (h *Handler) renderSerialsTable(c echo.Context, query string, page int) error {
	total, err := h.AsusService.CountSerials(query)
	if err != nil {
		return err
	}
	serials, err := h.AsusService.ListSerials(query, PageSize, (page-1)*PageSize)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.SerialsTable(serials, total, query, page))
}

// GET "/admin/garantias/series"
func (h *Handler) HandleSerialsShow(c echo.Context) error {
	query, page := parseSerialsQuery(c)
	total, err := h.AsusService.CountSerials(query)
	if err != nil {
		return err
	}
	serials, err := h.AsusService.ListSerials(query, PageSize, (page-1)*PageSize)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, garantias.SerialsShow(serials, total, query, page))
}

// GET "/admin/garantias/series/list" (htmx partial: table only)
func (h *Handler) HandleSerialsListShow(c echo.Context) error {
	query, page := parseSerialsQuery(c)
	return h.renderSerialsTable(c, query, page)
}

// GET "/admin/garantias/series/insert"
func (h *Handler) HandleSerialsInsertionFormShow(c echo.Context) error {
	return util.Render(c, http.StatusOK, garantias.SerialsInsertionForm())
}

// insertSerials normalizes, validates, dedupes and stores a batch of raw
// serial values, and renders the refreshed table plus an OOB summary.
func (h *Handler) insertSerials(c echo.Context, raw []string) error {
	seen := make(map[string]bool)
	var sns []string
	var invalid []string
	for _, v := range raw {
		sn := h.AsusService.NormalizeSerial(v)
		if sn == "" || seen[sn] {
			continue
		}
		seen[sn] = true
		if !serialRegexp.MatchString(sn) {
			invalid = append(invalid, sn)
			continue
		}
		sns = append(sns, sn)
	}
	if len(sns) == 0 && len(invalid) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "No se encontró ninguna serie para agregar")
	}

	inserted, err := h.AsusService.InsertSerials(sns)
	if err != nil {
		return err
	}
	duplicates := len(sns) - inserted

	total, err := h.AsusService.CountSerials("")
	if err != nil {
		return err
	}
	serials, err := h.AsusService.ListSerials("", PageSize, 0)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK,
		garantias.SerialsTableWithSummary(serials, total, inserted, duplicates, invalid))
}

// POST "/admin/garantias/series" (manual insertion, one serial per line)
func (h *Handler) HandleSerialsInsertion(c echo.Context) error {
	return h.insertSerials(c, strings.Split(c.FormValue("Serials"), "\n"))
}

// POST "/admin/garantias/series/csv"
func (h *Handler) HandleSerialsCSVUpload(c echo.Context) error {
	file, err := c.FormFile("SerialsFile")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Debe proporcionar el archivo de series")
	}
	src, err := file.Open()
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Error al abrir el archivo de series")
	}
	defer src.Close()

	// One serial per row; only the first column is read, so plain text
	// files (one serial per line) work too.
	reader := csv.NewReader(src)
	reader.FieldsPerRecord = -1
	var raw []string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "Error al leer el archivo de series")
		}
		if len(record) == 0 {
			continue
		}
		value := strings.TrimPrefix(record[0], "\uFEFF")
		if len(raw) == 0 && serialHeaderNames[strings.ToUpper(strings.TrimSpace(value))] {
			continue
		}
		raw = append(raw, value)
	}
	return h.insertSerials(c, raw)
}
