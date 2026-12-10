-- PostgreSQL migration for Cotizaciones. IDs de usuarios pertenecen a Team Support;
-- no se crea una tabla local de usuarios ni se alteran sus roles globales.
CREATE SCHEMA IF NOT EXISTS cotizaciones;

CREATE TABLE IF NOT EXISTS cotizaciones.user_permissions (
    user_id text PRIMARY KEY,
    module_role varchar(20) NOT NULL CHECK (module_role IN ('Administrador','Contabilidad','Vendedor')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS cotizaciones.clients (
    id bigserial PRIMARY KEY,
    document_type varchar(10),
    document_number varchar(20) NOT NULL UNIQUE,
    business_name varchar(250) NOT NULL,
    contact_name varchar(200), email varchar(254), phone varchar(40), address text,
    active boolean NOT NULL DEFAULT true,
    registered_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_cot_clients_owner ON cotizaciones.clients(registered_by);
CREATE INDEX IF NOT EXISTS ix_cot_clients_name ON cotizaciones.clients USING gin (to_tsvector('simple', business_name));

CREATE TABLE IF NOT EXISTS cotizaciones.categories (
    id bigserial PRIMARY KEY,
    name varchar(120) NOT NULL UNIQUE,
    description text,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS cotizaciones.products (
    id bigserial PRIMARY KEY,
    category_id bigint REFERENCES cotizaciones.categories(id) ON DELETE SET NULL,
    code varchar(80) NOT NULL UNIQUE,
    name varchar(250) NOT NULL,
    description text,
    unit varchar(40) NOT NULL DEFAULT 'Unidad',
    reference_price numeric(18,2) NOT NULL DEFAULT 0 CHECK (reference_price >= 0),
    currency char(3) NOT NULL DEFAULT 'PEN' CHECK (currency IN ('PEN','USD')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_cot_products_name ON cotizaciones.products(name);

CREATE TABLE IF NOT EXISTS cotizaciones.quotes (
    id bigserial PRIMARY KEY,
    code varchar(80) NOT NULL UNIQUE,
    client_id bigint NOT NULL REFERENCES cotizaciones.clients(id),
    seller_id text NOT NULL,
    issued_at timestamptz NOT NULL DEFAULT now(),
    due_date date NOT NULL,
    currency char(3) NOT NULL CHECK (currency IN ('PEN','USD')),
    subtotal numeric(18,2) NOT NULL DEFAULT 0,
    discount numeric(18,2) NOT NULL DEFAULT 0 CHECK (discount >= 0),
    tax_rate numeric(6,2) NOT NULL DEFAULT 18 CHECK (tax_rate BETWEEN 0 AND 100),
    tax numeric(18,2) NOT NULL DEFAULT 0,
    total numeric(18,2) NOT NULL DEFAULT 0,
    state varchar(20) NOT NULL DEFAULT 'Borrador' CHECK (state IN ('Borrador','Enviada','Aceptada','Rechazada','Vencida','Anulada')),
    notes text,
    cancellation_reason varchar(500), rejection_reason varchar(500),
    cancelled_at timestamptz, cancelled_by text,
    created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz
);
CREATE INDEX IF NOT EXISTS ix_cot_quotes_seller ON cotizaciones.quotes(seller_id, issued_at DESC);
CREATE INDEX IF NOT EXISTS ix_cot_quotes_client ON cotizaciones.quotes(client_id);
CREATE INDEX IF NOT EXISTS ix_cot_quotes_state ON cotizaciones.quotes(state);

CREATE TABLE IF NOT EXISTS cotizaciones.quote_lines (
    id bigserial PRIMARY KEY,
    quote_id bigint NOT NULL REFERENCES cotizaciones.quotes(id) ON DELETE CASCADE,
    product_id bigint REFERENCES cotizaciones.products(id) ON DELETE SET NULL,
    product_name varchar(250) NOT NULL,
    description text,
    quantity numeric(18,2) NOT NULL CHECK (quantity > 0),
    unit_price numeric(18,2) NOT NULL CHECK (unit_price >= 0),
    discount numeric(18,2) NOT NULL DEFAULT 0 CHECK (discount >= 0),
    subtotal numeric(18,2) NOT NULL
);
CREATE INDEX IF NOT EXISTS ix_cot_quote_lines_quote ON cotizaciones.quote_lines(quote_id);

CREATE TABLE IF NOT EXISTS cotizaciones.quote_history (
    id bigserial PRIMARY KEY,
    quote_id bigint NOT NULL REFERENCES cotizaciones.quotes(id) ON DELETE CASCADE,
    user_id text NOT NULL,
    previous_state varchar(20),
    new_state varchar(20) NOT NULL,
    comment varchar(500),
    changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_cot_history_quote ON cotizaciones.quote_history(quote_id, changed_at);

CREATE TABLE IF NOT EXISTS cotizaciones.audit_log (
    id bigserial PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    user_id text,
    entity varchar(80) NOT NULL,
    entity_id text NOT NULL,
    action varchar(30) NOT NULL,
    changes jsonb NOT NULL DEFAULT '{}'::jsonb,
    ip inet
);
