# Team Support Perú - Arquitectura del sitio web

Guía corta para quien se incorpora al proyecto. El detalle técnico (variables de
entorno, migraciones, módulo ASUS) está en [`src/README.md`](../src/README.md).

## 1. Qué es

Una sola aplicación web en **Go** que sirve el sitio público de Team Support Perú
(`www.teamsupportperu.com`) y su panel de administración:

| Módulo | Ruta | Para quién |
| :--- | :--- | :--- |
| Páginas informativas, cobertura, ticket, landing, encuestas | `/`, `/ticket`, `/landing` | Público |
| Libro de reclamaciones | `/book` | Público (se envía por correo) |
| Tienda, carrito y checkout con pago **Izipay** | `/store`, `/cart`, `/checkout` | Público / clientes |
| Catálogo de garantías extendidas | `/garantia` | Público |
| Campaña ASUS "TE DA +MÁS" (registro de garantía con comprobante) | `/asus` | Público |
| Back office: tienda, usuarios, dispositivos, tipo de cambio, páginas | `/admin` | `ADMIN` (dispositivos: también `RECORDER`) |
| Panel de garantías ASUS | `/admin/garantias` | `ADMIN` y `GARANTIAS` |

## 2. Vista general

```mermaid
flowchart LR
    U[Navegador] -->|HTTPS| T[Traefik v2<br/>TLS Let's Encrypt]
    T -->|http :8080<br/>red http_network| A[Contenedor app<br/>Go / Echo]
    A -->|red postgres-network<br/>host db:5432| P[(PostgreSQL<br/>contenedor aparte)]
    A --> V1[[Volumen imágenes<br/>/srv/app/images]]
    A --> V2[[Volumen comprobantes<br/>/srv/app/uploads/garantias]]
    A -->|SMTP TLS| M[Servidor de correo]
    A -->|formulario firmado| I[Izipay]
    I -->|IPN /notification/izipay/pay| A
    A -->|verificación| R[Google reCAPTCHA v3]
```

- Todo el HTML se genera en el servidor; no hay SPA ni API separada.
- **Un solo servidor Debian 12** con Nix y Docker. Traefik y PostgreSQL corren en
  contenedores propios, fuera de este repositorio.

## 3. Stack

| Capa | Tecnología |
| :--- | :--- |
| Backend | Go 1.26, Echo v4, pgx v5 (pool), sesiones con `gorilla/sessions` (cookie) |
| Vistas | [templ](https://templ.guide) (`.templ` → `_templ.go` generado) + **htmx** |
| Estilos / JS | Tailwind CSS 3, esbuild (empaqueta `view/js` en `main.js`) |
| Base de datos | PostgreSQL 16, esquema base `db/init.sql` + migraciones `golang-migrate` |
| Otros | Correo con `go-mail`, PDF con `maroto`, pagos Izipay, reCAPTCHA v3 |
| Build y entornos | **Nix** (imágenes Docker reproducibles), Podman en desarrollo, Docker en producción |

## 4. Organización del código

```
/                 Infraestructura: base.nix, dev.nix, prod.nix, *_run.sh
src/
  cmd/server/     main.go: configuración, servicios y TABLA DE RUTAS completa
  cmd/seeder/     CLI para crear/promover un usuario ADMIN (o resetear clave)
  middleware/     Auth (sesión → usuario), Cart, control de roles
  handler/        Controladores HTTP: public/, admin/<módulo>/, notification/
  service/        Lógica de negocio y SQL (un servicio por dominio)
  model/          Tipos de dominio
  view/           Plantillas templ por módulo + layout + JS
  assets/static/  Estáticos; en producción se embeben en el binario (go:embed)
  config/         Constantes (rutas, moneda, paginación, códigos ASUS)
  db/             init.sql (base) y migrations/ (cambios nuevos)
```

**Flujo de una petición:** Echo → middlewares globales (log, recover, gzip,
sesión) → `Auth` (carga el usuario si hay sesión) → middleware de rol →
handler → service (SQL con pgx) → componente templ → HTML. Las respuestas
parciales para htmx usan los mismos componentes.

**Roles** (`users.role`): `NORMAL` (cliente, se registra solo), `RECORDER`
(registra dispositivos), `GARANTIAS` (solo panel ASUS) y `ADMIN` (todo). El
primer `ADMIN` se crea con `cmd/seeder`.

**Flujo de pago:** el checkout crea la orden y una transacción → el cliente
paga en Izipay con un formulario firmado → Izipay notifica a
`/notification/izipay/pay` (se valida la firma) → se actualiza la transacción,
se descuenta stock y se envían correos al cliente y a la empresa. Con
`APP_ENV=development` Izipay funciona en modo **TEST**.

## 5. Datos

- Tablas principales: `users`/`sessions`; tienda (`store_categories`,
  `store_items`, `store_products`, `exchange_rates`, `images`); pedidos
  (`store_orders`, `order_products`, `store_transactions`); dispositivos
  (`store_devices*`); encuestas y `landing`; `book_entries`; ASUS
  (`asus_serials`, `asus_registrations`).
- **Regla:** `db/init.sql` es la base y **no se edita**. Todo cambio de esquema
  es una migración nueva: `make migrate-create name=...` → editar `up`/`down`
  → `make migrate-up`.
- Archivos fuera de la BD: imágenes de productos (`./images`, públicas en
  `/images`) y comprobantes ASUS (`./uploads/garantias`, **privados**). En
  producción ambos son volúmenes Docker y deben incluirse en los respaldos.

## 6. Entorno de desarrollo

Requisitos: Linux con Nix y Podman, y una llave SSH.

1. En la raíz del repo, crear `.env` (variables de la app, ver `src/README.md`)
   y `.dev.env` con `POSTGRES_DB`, `POSTGRES_PASSWORD` (iguales a `DB_NAME` /
   `DB_PASSWORD`), `NIX_STORE` (normalmente `/nix/store`), `SSH_PUBKEY` y
   `DEV_CMD` (comando a ejecutar mientras viven los contenedores, p. ej. tu
   editor o un shell).
2. Construir y cargar la imagen: `nix-build dev.nix && ./result | podman load`.
3. `./dev_run.sh` levanta PostgreSQL (inicializado con `init.sql`) y el
   contenedor de la app, con `src/` montado en `/srv/app`.
4. Dentro del contenedor de la app: `make migrate-up` y luego
   `make live APP_ENV=development`. La web queda en `http://localhost:8080`
   y `air` recompila al guardar.

## 7. Producción

Servidor Debian 12, un único usuario con acceso. El repo está clonado en
`~/docker/team-support` y el `.env` con los secretos vive en esa carpeta
(ignorado por git). PostgreSQL corre en otro contenedor en la red `postgres-network` con alias
`db`; Traefik v2 en `http_network`.

**Despliegue** (en el servidor, desde `~/docker/team-support`):

```sh
git pull
nix-build prod.nix                 # compila app + imagen (resultado: ./result)
./result | docker load             # carga team-support_prod:latest
docker run --rm --network postgres-network --env-file .env \
  -w /src team-support_prod:latest make migrate-up   # migraciones pendientes
docker rm -f team-support_prod     # detiene la versión anterior
./proxy_run.sh                     # arranca la nueva con las etiquetas de Traefik
```

- `proxy_run.sh` llama a `prod_run.sh` (que hace `docker run` con
  `--restart unless-stopped`, el `.env` y los volúmenes
  `team-support_prod_store-images` y `team-support_prod_store-uploads-garantias`)
  y añade las redes y las etiquetas de Traefik: HTTPS con Let's Encrypt y
  redirección de `teamsupportperu.com` a `WEBSERVER_HOSTNAME` (www).
- Los nombres del contenedor y de los volúmenes salen del nombre de la carpeta
  del repo (`team-support`); se pueden cambiar en `.prod.env`.
- Crear/resetear un admin:
  `docker exec -it team-support_prod seeder -email ... -name ... -password ...`.
- Logs: `docker logs -f team-support_prod`.

## 8. Pendientes y advertencias

- **No hay tests automatizados** ni CI; verificar a mano antes de desplegar.
- `ASUS_SKIP_SERIAL_CHECK=true` es **temporal**: acepta series no autorizadas
  (marcadas como provisionales) hasta recibir la lista oficial de ASUS.
- La conexión a la BD está fija a usuario `postgres`, host `db`, sin SSL.
- Depende de un solo servidor y una sola persona con acceso: documentar dónde
  están los respaldos de PostgreSQL y de los dos volúmenes.
- Versión de `templ` en Nix debe coincidir con la de `go.mod` (hoy v0.3.1001).
