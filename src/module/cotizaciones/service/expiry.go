package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MarkExpired debe ejecutarse diariamente con el scheduler anfitrión.
// El vencimiento automático queda atribuido al actor técnico SYSTEM, no al vendedor.
// Historial y auditoría se escriben en la misma sentencia para evitar registros parciales.
func MarkExpired(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	tag, err := db.Exec(ctx, `WITH vencidas AS (
        UPDATE cotizaciones.quotes
           SET state='Vencida', updated_at=now()
         WHERE state='Enviada'
           AND due_date < (now() AT TIME ZONE 'America/Lima')::date
        RETURNING id
    ), historial AS (
        INSERT INTO cotizaciones.quote_history(quote_id,user_id,previous_state,new_state,comment)
        SELECT id, 'SYSTEM', 'Enviada', 'Vencida', 'Vencimiento automático'
          FROM vencidas
        RETURNING quote_id
    )
    INSERT INTO cotizaciones.audit_log(user_id,entity,entity_id,action,changes)
    SELECT 'SYSTEM','Cotizacion',quote_id::text,'Vencer',
           jsonb_build_object('estadoAnterior','Enviada','estadoNuevo','Vencida')
      FROM historial`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
