package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"alc/module/cotizaciones/repository"
)

// ValidateQuoteInput centraliza las validaciones independientes de PostgreSQL.
// La validación de existencia, propiedad y precio vigente de productos se realiza
// en el repositorio, dentro de la transacción que guarda la cotización.
func ValidateQuoteInput(in repository.QuoteInput, now time.Time) error {
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency != "PEN" && currency != "USD" {
		return fmt.Errorf("la moneda debe ser PEN o USD")
	}
	if len(in.Lines) == 0 {
		return fmt.Errorf("la cotización debe tener al menos un detalle")
	}
	if !finite(in.Discount) || in.Discount < 0 {
		return fmt.Errorf("el descuento general no puede ser negativo ni inválido")
	}
	if !finite(in.TaxRate) || in.TaxRate < 0 || in.TaxRate > 100 {
		return fmt.Errorf("el porcentaje de IGV debe estar entre 0 y 100")
	}
	due, err := time.Parse("2006-01-02", strings.TrimSpace(in.DueDate))
	if err != nil {
		return fmt.Errorf("la fecha de vencimiento debe tener formato AAAA-MM-DD")
	}
	lima := time.FixedZone("America/Lima", -5*60*60)
	today := now.In(lima).Format("2006-01-02")
	if due.Format("2006-01-02") < today {
		return fmt.Errorf("la fecha de vencimiento no puede ser anterior a hoy")
	}

	var subtotal float64
	for i, line := range in.Lines {
		if !finite(line.Quantity) || line.Quantity <= 0 {
			return fmt.Errorf("el detalle %d debe tener una cantidad mayor que cero", i+1)
		}
		if !finite(line.UnitPrice) || line.UnitPrice < 0 {
			return fmt.Errorf("el precio del detalle %d no es válido", i+1)
		}
		if !finite(line.Discount) || line.Discount < 0 {
			return fmt.Errorf("el descuento del detalle %d no es válido", i+1)
		}
		if line.ProductID == nil && strings.TrimSpace(line.ProductName) == "" {
			return fmt.Errorf("el concepto personalizado del detalle %d debe tener nombre", i+1)
		}
		gross := RoundMoney(line.Quantity * line.UnitPrice)
		if line.Discount > gross {
			return fmt.Errorf("el descuento del detalle %d supera su importe", i+1)
		}
		subtotal += gross - line.Discount
	}
	subtotal = RoundMoney(subtotal)
	if in.Discount > subtotal {
		return fmt.Errorf("el descuento general no puede superar el subtotal")
	}
	return nil
}

// RoundMoney aplica redondeo comercial a dos decimales (mitades alejándose de cero).
func RoundMoney(value float64) float64 {
	return math.Round(value*100) / 100
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
