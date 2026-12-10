package public

import (
	"alc/handler/util"
	"alc/model/asus"
	"alc/view/page"
	"net/http"
	gomail "net/mail"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/labstack/echo/v4"
)

const asusMaxReceiptSize = 5 << 20 // 5 MB

var (
	asusDNIRegexp   = regexp.MustCompile(`^[0-9]{8}$`)
	asusPhoneRegexp = regexp.MustCompile(`^[0-9]{9}$`)

	asusReceiptExts = map[string]bool{
		".jpg":  true,
		".jpeg": true,
		".png":  true,
		".pdf":  true,
	}
)

func (h *Handler) HandleAsusFormShow(c echo.Context) error {
	captchaSiteKey := h.CaptchaService.GetSiteKey()
	return util.Render(c, http.StatusOK, page.AsusForm(captchaSiteKey))
}

// HandleAsusSerialCheck powers the inline (htmx) validation of the serial
// number input on step 2 of the form.
func (h *Handler) HandleAsusSerialCheck(c echo.Context) error {
	sn := h.AsusService.NormalizeSerial(c.FormValue("SerialNumber"))
	if sn == "" {
		return util.Render(c, http.StatusOK, page.AsusSerialStatus(asus.SerialInvalid, true))
	}
	status, err := h.AsusService.GetSerialStatus(sn)
	if err != nil {
		return err
	}
	return util.Render(c, http.StatusOK, page.AsusSerialStatus(status, false))
}

func (h *Handler) HandleAsusRegistration(c echo.Context) error {
	// Captcha verification
	captchaResponse := c.FormValue("g-recaptcha-response")
	remoteIP := c.RealIP()
	valid, score, err := h.CaptchaService.Verify(captchaResponse, remoteIP)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Error de verificación del captcha")
	}
	if !valid || score < 0.6 {
		return echo.NewHTTPError(http.StatusBadRequest, "Error de verificación del captcha")
	}

	// Parse and validate request
	var reg asus.Registration
	reg.Name = strings.TrimSpace(c.FormValue("Name"))
	reg.DNI = strings.TrimSpace(c.FormValue("DNI"))
	reg.Phone = strings.TrimSpace(c.FormValue("Phone"))
	reg.Email = strings.ToLower(strings.TrimSpace(c.FormValue("Email")))
	reg.SerialNumber = h.AsusService.NormalizeSerial(c.FormValue("SerialNumber"))

	if reg.Name == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Ingrese su nombre completo")
	}
	if !asusDNIRegexp.MatchString(reg.DNI) {
		return echo.NewHTTPError(http.StatusBadRequest, "El DNI debe tener exactamente 8 dígitos")
	}
	if !asusPhoneRegexp.MatchString(reg.Phone) {
		return echo.NewHTTPError(http.StatusBadRequest, "El celular debe tener exactamente 9 dígitos")
	}
	address, err := gomail.ParseAddress(reg.Email)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Email inválido")
	}
	reg.Email = address.Address
	if reg.SerialNumber == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Ingrese el número de serie")
	}

	// Validate receipt file
	receipt, err := c.FormFile("Receipt")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Adjunte la foto de su comprobante")
	}
	if receipt.Size > asusMaxReceiptSize {
		return echo.NewHTTPError(http.StatusBadRequest, "El comprobante supera el tamaño máximo de 5 MB")
	}
	if !asusReceiptExts[strings.ToLower(filepath.Ext(receipt.Filename))] {
		return echo.NewHTTPError(http.StatusBadRequest, "Formato de archivo no permitido (solo .jpg, .jpeg, .png o .pdf)")
	}

	// Check the serial before touching the disk
	status, err := h.AsusService.GetSerialStatus(reg.SerialNumber)
	if err != nil {
		return err
	}
	switch status {
	case asus.SerialInvalid:
		return echo.NewHTTPError(http.StatusBadRequest, "El número de serie no es válido para esta campaña")
	case asus.SerialRegistered:
		return echo.NewHTTPError(http.StatusConflict, "Este número de serie ya fue registrado")
	}

	// Save receipt and insert registration
	filename, err := h.AsusService.SaveReceipt(receipt)
	if err != nil {
		return err
	}
	reg.ReceiptFilename = filename
	if _, err := h.AsusService.InsertRegistration(reg); err != nil {
		return err
	}

	// Respond
	_, ok := c.Request().Header[http.CanonicalHeaderKey("HX-Request")]
	if !ok {
		return util.Render(c, http.StatusOK, page.AsusSuccessPage())
	}
	return util.Render(c, http.StatusOK, page.AsusSuccess())
}
