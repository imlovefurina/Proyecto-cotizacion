package service

import (
	"testing"
	"time"

	"alc/module/cotizaciones/repository"
)

func TestValidateQuoteInput(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.FixedZone("PET", -5*60*60))
	valid := repository.QuoteInput{
		DueDate: "2026-12-10", Currency: "PEN", Discount: 10, TaxRate: 18,
		Lines: []repository.QuoteLine{{ProductName: "Servicio", Quantity: 2, UnitPrice: 100, Discount: 5}},
	}
	if err := ValidateQuoteInput(valid, now); err != nil {
		t.Fatalf("se esperaba una cotización válida: %v", err)
	}

	cases := []struct {
		name string
		edit func(*repository.QuoteInput)
	}{
		{"sin detalles", func(x *repository.QuoteInput) { x.Lines = nil }},
		{"cantidad cero", func(x *repository.QuoteInput) { x.Lines[0].Quantity = 0 }},
		{"descuento de línea excesivo", func(x *repository.QuoteInput) { x.Lines[0].Discount = 201 }},
		{"descuento general excesivo", func(x *repository.QuoteInput) { x.Discount = 196 }},
		{"moneda inválida", func(x *repository.QuoteInput) { x.Currency = "EUR" }},
		{"fecha vencida", func(x *repository.QuoteInput) { x.DueDate = "2026-12-02" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := valid
			input.Lines = append([]repository.QuoteLine(nil), valid.Lines...)
			tc.edit(&input)
			if err := ValidateQuoteInput(input, now); err == nil {
				t.Fatal("se esperaba un error de validación")
			}
		})
	}
}
