
let cotizacionesCache = [];
let cotizacionEditandoId = null;
let productosCache = [];

// Acciones de cambio de estado que la pantalla sabe mostrar (lista blanca).
// Qué botones aparecen lo decide la API en "transicionesPermitidas" según estado y rol.
const ACCIONES_ESTADO = {
  Enviada: { etiqueta: "Enviar", titulo: "Enviar cotización", motivo: false },
  Aceptada: { etiqueta: "Aceptar", titulo: "Marcar cotización como aceptada", motivo: false },
  Rechazada: { etiqueta: "Rechazar", titulo: "Rechazar cotización", motivo: true },
  Anulada: { etiqueta: "Anular", titulo: "Anular cotización", motivo: true }
};
const MOTIVO_MINIMO = 10;
let cambioEstadoPendiente = null; // { id, estado }
let cotizacionEditandoPuedeEditar = true;

async function inicializarCotizaciones() {
  const pagina = document.querySelector('[data-cotizaciones-page="cotizaciones"]');
  if (!pagina || pagina.dataset.inicializada === "true") return;
  pagina.dataset.inicializada = "true";
  limpiarFormulario();
  document.getElementById("buscarCotizacion")?.addEventListener("input", renderizarTablaCotizaciones);
  document.getElementById("filtroEstado")?.addEventListener("change", renderizarTablaCotizaciones);
  document.getElementById("descuentoCabecera")?.addEventListener("input", recalcularResumen);
  document.getElementById("porcentajeIgv")?.addEventListener("input", recalcularResumen);
  await cargarProductos();
  await cargarCotizaciones();
}
document.addEventListener("DOMContentLoaded", inicializarCotizaciones);
document.body.addEventListener("htmx:afterSwap", inicializarCotizaciones);

function mostrarEstado(mensaje, esError = false) {
  const el = document.getElementById("mensajeEstado");
  if (!el) return;
  el.textContent = mensaje;
  el.style.color = esError ? "#dc2626" : "#15803d";
}

function extraerMensajeError(data, status) {
  if (data?.mensaje) return data.codigo ? `${data.mensaje} (Código: ${data.codigo})` : data.mensaje;
  if (data?.errors) return Object.values(data.errors).flat().join(" ");
  return data?.title || `Error HTTP ${status}`;
}

function agregarItem(item = {}) {
  const tbody = document.getElementById("itemsCotizacionBody");
  if (!tbody) return;

  const tr = document.createElement("tr");
  tr.dataset.productoId = item.productoId ?? "";

  const nombre = item.nombreProducto ?? item.descripcion ?? "";
  const cantidad = item.cantidad ?? 1;
  const precio = item.precioUnitario ?? 0;
  const descuento = item.descuento ?? 0;

  tr.innerHTML = `
    <td><input type="text" class="item-nombre" list="listaProductos" maxlength="200" value="${escaparHtml(nombre)}" placeholder="Busca por código o nombre, o escribe libre" /></td>
    <td><input type="number" step="0.01" min="0.01" class="item-cantidad" value="${cantidad}" /></td>
    <td><input type="number" step="0.01" min="0" class="item-precio" value="${precio}" /></td>
    <td><input type="number" step="0.01" min="0" class="item-descuento" value="${descuento}" /></td>
    <td class="item-subtotal">0.00</td>
    <td><button type="button" class="secundario" onclick="eliminarFilaItem(this)">Quitar</button></td>
  `;

  tr.querySelectorAll("input").forEach((inp) => {
    inp.addEventListener("input", recalcularResumen);
  });

  const inputNombre = tr.querySelector(".item-nombre");

inputNombre.addEventListener("input", () => {
  tr.dataset.productoId = "";

  const valor = inputNombre.value.trim().toLowerCase();
  if (productosCache.some((x) => etiquetaProducto(x).toLowerCase() === valor)) {
    aplicarProducto(tr);
  }
});

// Respaldo: si escribió solo el código exacto y salió del campo
inputNombre.addEventListener("change", () => aplicarProducto(tr));
  tbody.appendChild(tr);
  recalcularResumen();
}

function eliminarFilaItem(boton) {
  const tbody = document.getElementById("itemsCotizacionBody");
  const fila = boton.closest("tr");
  if (fila) fila.remove();
  if (tbody && tbody.children.length === 0) {
    agregarItem();
  }
  recalcularResumen();
}

function obtenerItemsFormulario() {
  const filas = document.querySelectorAll("#itemsCotizacionBody tr");
  const items = [];

  filas.forEach((tr) => {
    const nombreProducto = tr.querySelector(".item-nombre")?.value.trim() ?? "";
    const cantidad = parseFloat(tr.querySelector(".item-cantidad")?.value) || 0;
    const precioUnitario = parseFloat(tr.querySelector(".item-precio")?.value) || 0;
    const descuento = parseFloat(tr.querySelector(".item-descuento")?.value) || 0;
    const productoId = tr.dataset.productoId ? Number(tr.dataset.productoId) : null;

    if (nombreProducto || cantidad > 0 || precioUnitario > 0) {
      items.push({ productoId, nombreProducto, cantidad, precioUnitario, descuento });
    }
  });

  return items;
}

function recalcularResumen() {
  const filas = document.querySelectorAll("#itemsCotizacionBody tr");
  let sumaItems = 0;

  filas.forEach((tr) => {
    const cantidad = parseFloat(tr.querySelector(".item-cantidad")?.value) || 0;
    const precio = parseFloat(tr.querySelector(".item-precio")?.value) || 0;
    const descuento = parseFloat(tr.querySelector(".item-descuento")?.value) || 0;
    const subtotalFila = Math.max(0, cantidad * precio - descuento);

    const celdaSubtotal = tr.querySelector(".item-subtotal");
    if (celdaSubtotal) celdaSubtotal.textContent = subtotalFila.toFixed(2);
    sumaItems += subtotalFila;
  });

  const descuentoCabecera = parseFloat(document.getElementById("descuentoCabecera")?.value) || 0;
  const porcentajeIgv = parseFloat(document.getElementById("porcentajeIgv")?.value) || 0;

  const baseImponible = Math.max(0, sumaItems - descuentoCabecera);
  const igv = baseImponible * (porcentajeIgv / 100);
  const total = baseImponible + igv;

  document.getElementById("resumenSubtotal").textContent = baseImponible.toFixed(2);
  document.getElementById("resumenIgv").textContent = igv.toFixed(2);
  document.getElementById("resumenTotal").textContent = total.toFixed(2);
}

async function guardarCotizacion() {
  if (cotizacionEditandoId && !cotizacionEditandoPuedeEditar) {
    mostrarEstado("Esta cotización ya no se puede editar (solo se editan los borradores y las enviadas).", true);
    return;
  }

  const numeroDocumento = document.getElementById("numeroDocumento")?.value.trim() ?? "";
  const razonSocial = document.getElementById("razonSocial")?.value.trim() ?? "";
  const fechaVencimiento = document.getElementById("fechaVencimiento")?.value ?? "";
  const items = obtenerItemsFormulario();

  if (!numeroDocumento) {
    mostrarEstado("Ingresa el número de documento (DNI o RUC) del cliente.", true);
    return;
  }
  if (!fechaVencimiento) {
    mostrarEstado("Selecciona una fecha de vencimiento.", true);
    return;
  }
  if (items.length === 0 || items.some((i) => !i.nombreProducto || i.cantidad <= 0)) {
    mostrarEstado("Agrega al menos un ítem válido con nombre y cantidad mayor a 0.", true);
    return;
  }
  const igvIngresado = parseFloat(document.getElementById("porcentajeIgv")?.value);
  const codigoOt = document.getElementById("otCodigo")?.value.trim() || null;
  const tipoDocumentoSel = document.getElementById("tipoDocumento")?.value || null;
  const tipoDocumento =
    tipoDocumentoSel || (numeroDocumento.length === 11 ? "RUC" : numeroDocumento.length === 8 ? "DNI" : null);
  // Los nombres de campo deben coincidir con los DTO del backend
  
  const payload = {
    codigo: codigoOt,
    numeroDocumento,
    tipoDocumento,
    razonSocial: razonSocial || null,
    nombreContacto: document.getElementById("nombreContacto")?.value.trim() || null,
    correo: document.getElementById("correoCliente")?.value.trim() || null,
    telefono: document.getElementById("telefonoCliente")?.value.trim() || null,
    direccion: document.getElementById("direccionCliente")?.value.trim() || null,
    fechaVencimiento,
    moneda: document.getElementById("moneda")?.value || "PEN",
    descuento: parseFloat(document.getElementById("descuentoCabecera")?.value) || 0,
    porcentajeIgv: Number.isNaN(igvIngresado) ? 18 : igvIngresado,
    observaciones: document.getElementById("observaciones")?.value.trim() || null,
    detalles: items
  };
  if (Number.isNaN(payload.porcentajeIgv)) payload.porcentajeIgv = 18;

  const esEdicion = Boolean(cotizacionEditandoId);
  const url = esEdicion
    ? `${API_BASE_URL}/cotizaciones/${cotizacionEditandoId}`
    : `${API_BASE_URL}/cotizaciones`;
  const metodo = esEdicion ? "PUT" : "POST";

  try {
    const resp = await fetch(url, {
      method: metodo,
      headers: obtenerHeaders(),
      body: JSON.stringify(payload)
    });

    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      mostrarEstado(extraerMensajeError(data, resp.status), true);
      return;
    }

    mostrarEstado(
      esEdicion
        ? `Cotización ${data.codigo || ""} actualizada correctamente.`
        : `Cotización ${data.codigo || ""} registrada correctamente.`
    );
    limpiarFormulario();
    await cargarCotizaciones();
  } catch (err) {
    mostrarEstado(`No se pudo conectar con la API: ${err.message}`, true);
  }
}

async function cargarCotizaciones() {
  try {
    const resp = await fetch(`${API_BASE_URL}/cotizaciones`, {
      headers: obtenerHeaders()
    });
    if (!resp.ok) {
  cotizacionesCache = [];
  renderizarTablaCotizaciones();
  const data = await resp.json().catch(() => ({}));
  if (resp.status === 401) { cerrarSesion(); return; }
  mostrarEstado(extraerMensajeError(data, resp.status), true);
  return;
}
    const data = await resp.json();
    cotizacionesCache = Array.isArray(data) ? data : (data.items ?? []);
    renderizarTablaCotizaciones();
  } catch (err) {
    mostrarEstado(`Error al listar cotizaciones: ${err.message}`, true);
  }
}

function fechaLocalISO(fecha) {
  const y = fecha.getFullYear();
  const m = String(fecha.getMonth() + 1).padStart(2, "0");
  const d = String(fecha.getDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function renderizarTablaCotizaciones() {
  const tbody = document.getElementById("tablaCotizacionesBody");
  if (!tbody) return;

  const texto = (document.getElementById("buscarCotizacion")?.value || "").trim().toLowerCase();
  const estadoFiltro = document.getElementById("filtroEstado")?.value || "";

  const filtradas = cotizacionesCache.filter((c) => {
    const codigo = (c.codigo || "").toLowerCase();
    const doc = (c.numeroDocumento || c.cliente?.numeroDocumento || "").toLowerCase();
    const cliente = (c.razonSocial || c.nombreCliente || c.cliente?.razonSocial || "").toLowerCase();
    const estado = c.estado || "";

    const coincideTexto = !texto || codigo.includes(texto) || doc.includes(texto) || cliente.includes(texto);
    const coincideEstado = !estadoFiltro || estado === estadoFiltro;
    return coincideTexto && coincideEstado;
  });
  tbody.innerHTML = "";
  if (filtradas.length === 0) {
    tbody.innerHTML = `<tr><td colspan="7">No hay cotizaciones para mostrar.</td></tr>`;
    return;
  }
  filtradas.forEach((c) => {
    const id = c.id ?? c.cotizacionId;
    const doc = c.numeroDocumento || c.cliente?.numeroDocumento || "-";
    const cliente = c.razonSocial || c.nombreCliente || c.cliente?.razonSocial || "-";
    const total = Number(c.total ?? 0).toFixed(2);
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>${escaparHtml(c.codigo || "-")}</td>
      <td>${escaparHtml(doc)}</td>
      <td>${escaparHtml(cliente)}</td>
      <td>${escaparHtml(c.moneda || "PEN")}</td>
      <td>${total}</td>
      <td>${htmlEstado(c)}</td>
      <td>${htmlAcciones(c, id)}</td>
    `;
    tbody.appendChild(tr);
  });
}

function htmlEstado(c) {
  const estado = c.estado || "-";
  const motivo = c.motivoAnulacion || c.motivoRechazo || "";
  const claseEstado = /^[A-Za-z]+$/.test(estado) ? `estado-${estado}` : "";
  const titulo = motivo ? ` title="${escaparHtml(motivo)}"` : "";
  return `<span class="estado ${claseEstado}"${titulo}>${escaparHtml(estado)}</span>`;
}

// Los botones salen de lo que la API permite; solo se dibujan acciones conocidas
function htmlAcciones(c, id) {
  const botones = [];
  botones.push(
    c.puedeEditar
      ? `<button type="button" class="secundario" onclick="editarCotizacion(${id})">Editar</button>`
      : `<button type="button" class="secundario" onclick="editarCotizacion(${id})">Ver</button>`
  );
  (c.transicionesPermitidas || []).forEach((estadoNuevo) => {
    const accion = ACCIONES_ESTADO[estadoNuevo];
    if (!accion) return;
    const etiqueta = (estadoNuevo === "Enviada" && c.estado === "Vencida")
      ? "Reactivar"
      : accion.etiqueta;
    botones.push(
      `<button type="button" class="secundario" onclick="abrirCambioEstado(${id}, '${estadoNuevo}')">${etiqueta}</button>`
    );
  });
  botones.push(
    `<button type="button" class="secundario" onclick="verHistorial(${id})">Historial</button>`
  );
  return botones.join(" ");
}

async function editarCotizacion(id) {
  try {
    const resp = await fetch(`${API_BASE_URL}/cotizaciones/${id}`, {
      headers: obtenerHeaders()
    });
    if (!resp.ok) {
      mostrarEstado("No se pudo cargar la cotización para editar.", true);
      return;
    }

    const c = await resp.json();
    cotizacionEditandoId = c.cotizacionId ?? id;

    document.getElementById("otCodigo").value = c.codigo || "";
    document.getElementById("numeroDocumento").value = c.numeroDocumento || "";
    document.getElementById("tipoDocumento").value = c.tipoDocumento || "";
    document.getElementById("razonSocial").value = c.razonSocial || "";
    document.getElementById("nombreContacto").value = c.nombreContacto || "";
    document.getElementById("correoCliente").value = c.correo || "";
    document.getElementById("telefonoCliente").value = c.telefono || "";
    document.getElementById("direccionCliente").value = c.direccion || "";
    document.getElementById("fechaVencimiento").value = (c.fechaVencimiento || "").slice(0, 10);
    document.getElementById("moneda").value = c.moneda || "PEN";
    document.getElementById("estadoCotizacion").value = c.estado || "Borrador";
    document.getElementById("porcentajeIgv").value = c.porcentajeIgv ?? 18;
    document.getElementById("observaciones").value = c.observaciones || "";

    const detalles = c.detalles || [];

    const descuentoItems = detalles.reduce((s, d) => s + (Number(d.descuento) || 0), 0);
    const descuentoGeneral = Math.max(0, (Number(c.descuento) || 0) - descuentoItems);
    document.getElementById("descuentoCabecera").value = descuentoGeneral.toFixed(2);

    const tbody = document.getElementById("itemsCotizacionBody");
    tbody.innerHTML = "";
    if (detalles.length > 0) {
      detalles.forEach((d) => agregarItem(d));
    } else {
      agregarItem();
    }

    recalcularResumen();
    aplicarModoFormulario(c);

    mostrarEstado(
      c.puedeEditar
        ? `Editando cotización ${c.codigo || id}.`
        : `Viendo cotización ${c.codigo || id} (solo lectura).`
    );
    document.getElementById("camposCotizacion")?.scrollIntoView({ behavior: "smooth", block: "start" });
  } catch (err) {
    mostrarEstado(`Error al obtener cotización: ${err.message}`, true);
  }
}
//nuevas funciones
function etiquetaProducto(p) {
  return `${p.codigo} - ${p.nombre}`;
}

async function cargarProductos() {
  try {
    const resp = await fetch(`${API_BASE_URL}/productos`, { headers: obtenerHeaders() });
    productosCache = resp.ok ? await resp.json() : [];
  } catch {
    productosCache = [];
  }

  const lista = document.getElementById("listaProductos");
  if (!lista) return;

  lista.innerHTML = productosCache
    .map(
      (p) =>
        `<option value="${escaparHtml(etiquetaProducto(p))}">${escaparHtml(p.moneda)} ${Number(p.precioReferencial).toFixed(2)}</option>`
    )
    .join("");
}

// Si lo escrito coincide con un producto del catálogo, vincula el ítem y completa nombre y precio
function aplicarProducto(tr) {
  const valor = tr.querySelector(".item-nombre").value.trim().toLowerCase();
  if (!valor) return;

  const p = productosCache.find(
    (x) =>
      etiquetaProducto(x).toLowerCase() === valor ||
      x.codigo.toLowerCase() === valor
  );
  if (!p) return;

  tr.dataset.productoId = p.productoId;
  tr.querySelector(".item-nombre").value = p.nombre;
  tr.querySelector(".item-precio").value = Number(p.precioReferencial).toFixed(2);

  const monedaCotizacion = document.getElementById("moneda")?.value;
  if (monedaCotizacion && p.moneda !== monedaCotizacion) {
    mostrarEstado(
      `Aviso: ${p.codigo} está en ${p.moneda} y la cotización en ${monedaCotizacion}. Revisa el precio.`,
      true
    );
  }

  recalcularResumen();
}
// Solo los borradores se editan; el resto se muestra bloqueado con el motivo si lo hay
function aplicarModoFormulario(c) {
  const campos = document.getElementById("camposCotizacion");
  const aviso = document.getElementById("avisoSoloLectura");

  cotizacionEditandoPuedeEditar = c ? Boolean(c.puedeEditar) : true;
  if (campos) campos.disabled = !cotizacionEditandoPuedeEditar;
  if (!aviso) return;

  if (!c || cotizacionEditandoPuedeEditar) {
    aviso.hidden = true;
    aviso.textContent = "";
    return;
  }

  let texto = `Cotización ${c.codigo} en estado "${c.estado}": solo lectura. Únicamente los borradores y las enviadas se pueden editar.`;
  if (c.motivoAnulacion) texto += ` Motivo de anulación: ${c.motivoAnulacion}`;
  if (c.motivoRechazo) texto += ` Motivo de rechazo: ${c.motivoRechazo}`;
  aviso.textContent = texto;
  aviso.hidden = false;
}

function abrirCambioEstado(id, estadoNuevo) {
  const accion = ACCIONES_ESTADO[estadoNuevo];
  const c = cotizacionesCache.find((x) => (x.id ?? x.cotizacionId) === id);
  if (!accion || !c) return;

  const reactivando = c.estado === "Vencida" && estadoNuevo === "Enviada";
  cambioEstadoPendiente = { id, estado: estadoNuevo, reactivando };
  const bloqueFecha = document.getElementById("dlgEstadoFechaBloque");
  const inputFecha = document.getElementById("dlgEstadoFecha");
  bloqueFecha.hidden = !reactivando;
  inputFecha.value = "";
  inputFecha.min = new Date().toLocaleDateString("en-CA", { timeZone: "America/Lima" });

  document.getElementById("dlgEstadoTitulo").textContent =
  `${reactivando ? "Reactivar cotización" : accion.titulo} ${c.codigo || ""}`.trim();
  document.getElementById("dlgEstadoTexto").textContent =
    `Estado actual: ${c.estado}. Nuevo estado: ${estadoNuevo}.` +
    (estadoNuevo === "Anulada" || estadoNuevo === "Rechazada"
      ? " Esta acción es definitiva: la cotización ya no podrá editarse ni cambiar de estado."
      : "");
  document.getElementById("dlgEstadoEtiqueta").textContent = accion.motivo
    ? "Motivo (obligatorio)"
    : "Comentario (opcional)";
  document.getElementById("dlgEstadoAyuda").textContent = accion.motivo
    ? `Explica por qué (mínimo ${MOTIVO_MINIMO} caracteres). Quedará en el historial.`
    : "Quedará registrado en el historial.";
  document.getElementById("dlgEstadoMotivo").value = "";
  document.getElementById("dlgEstadoError").textContent = "";
  document.getElementById("dlgEstadoConfirmar").disabled = false;
  document.getElementById("dlgEstado").showModal();
}

function cerrarDialogoEstado() {
  cambioEstadoPendiente = null;
  document.getElementById("dlgEstado").close();
}

async function confirmarCambioEstado() {
  if (!cambioEstadoPendiente) return;

  const { id, estado, reactivando } = cambioEstadoPendiente;
  const accion = ACCIONES_ESTADO[estado];
  const motivo = document.getElementById("dlgEstadoMotivo").value.trim();
  const fechaNueva = document.getElementById("dlgEstadoFecha").value;
  const errorEl = document.getElementById("dlgEstadoError");
  const boton = document.getElementById("dlgEstadoConfirmar");

  if (reactivando && !fechaNueva) {
    errorEl.textContent = "Indica la nueva fecha de vencimiento.";
    return;
  }

  if (accion.motivo && motivo.length < MOTIVO_MINIMO) {
    errorEl.textContent = `Indica el motivo (mínimo ${MOTIVO_MINIMO} caracteres).`;
    return;
  }

  boton.disabled = true; // evita doble clic
  errorEl.textContent = "";

  try {
    const resp = await fetch(`${API_BASE_URL}/cotizaciones/${id}/estado`, {
      method: "PUT",
      headers: obtenerHeaders(),
      body: JSON.stringify({
        estado,
        motivo: motivo || null,
        fechaVencimiento: reactivando ? fechaNueva : null
      })
    });
    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      errorEl.textContent = extraerMensajeError(data, resp.status);
      boton.disabled = false;
      // Si hubo conflicto, la pantalla puede estar desactualizada
      if (resp.status === 409) await cargarCotizaciones();
      return;
    }

    cerrarDialogoEstado();
    mostrarEstado(`Cotización ${data.codigo || ""} ahora está ${data.estado}.`);
    await cargarCotizaciones();

    // Si justo se estaba viendo esa cotización, refrescar su modo (editable / solo lectura)
    if (cotizacionEditandoId === id) {
      await editarCotizacion(id);
    }
  } catch (err) {
    errorEl.textContent = `No se pudo conectar con la API: ${err.message}`;
    boton.disabled = false;
  }
}

// Las fechas llegan en UTC sin zona; se muestran en hora local
function formatearFechaUtc(valor) {
  if (!valor) return "-";
  const texto = /Z|[+-]\d{2}:?\d{2}$/.test(valor) ? valor : `${valor}Z`;
  const fecha = new Date(texto);
  return Number.isNaN(fecha.getTime()) ? String(valor) : fecha.toLocaleString("es-PE");
}

async function verHistorial(id) {
  const c = cotizacionesCache.find((x) => (x.id ?? x.cotizacionId) === id);
  const tbody = document.getElementById("dlgHistorialBody");
  document.getElementById("dlgHistorialTitulo").textContent = `Historial ${c?.codigo || ""}`.trim();
  tbody.innerHTML = `<tr><td colspan="4">Cargando…</td></tr>`;
  document.getElementById("dlgHistorial").showModal();

  try {
    const resp = await fetch(`${API_BASE_URL}/cotizaciones/${id}/historial`, {
      headers: obtenerHeaders()
    });
    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      tbody.innerHTML = `<tr><td colspan="4">${escaparHtml(extraerMensajeError(data, resp.status))}</td></tr>`;
      return;
    }

    if (!Array.isArray(data) || data.length === 0) {
      tbody.innerHTML = `<tr><td colspan="4">Sin movimientos.</td></tr>`;
      return;
    }

    tbody.innerHTML = data
      .map((h) => {
        const cambio = h.estadoAnterior && h.estadoAnterior !== h.estadoNuevo
          ? `${h.estadoAnterior} → ${h.estadoNuevo}`
          : h.estadoNuevo;
        return `<tr>
          <td>${escaparHtml(formatearFechaUtc(h.fechaCambio))}</td>
          <td>${escaparHtml(h.usuarioNombre || "-")}</td>
          <td>${escaparHtml(cambio)}</td>
          <td>${escaparHtml(h.comentario || "")}</td>
        </tr>`;
      })
      .join("");
  } catch (err) {
    tbody.innerHTML = `<tr><td colspan="4">Error al cargar el historial: ${escaparHtml(err.message)}</td></tr>`;
  }
}

function limpiarFormulario() {
  cotizacionEditandoId = null;
  aplicarModoFormulario(null);
  document.getElementById("otCodigo").value = "";
  document.getElementById("numeroDocumento").value = "";
  document.getElementById("tipoDocumento").value = "";
  document.getElementById("razonSocial").value = "";
  document.getElementById("nombreContacto").value = "";
  document.getElementById("correoCliente").value = "";
  document.getElementById("telefonoCliente").value = "";
  document.getElementById("direccionCliente").value = "";
  const vencimiento = new Date();
  vencimiento.setDate(vencimiento.getDate() + 7);
  const campoVencimiento = document.getElementById("fechaVencimiento");
  campoVencimiento.min = fechaLocalISO(new Date()); // no se aceptan fechas pasadas
  campoVencimiento.value = fechaLocalISO(vencimiento);

  document.getElementById("moneda").value = "PEN";
  document.getElementById("estadoCotizacion").value = "Borrador";
  document.getElementById("descuentoCabecera").value = "0";
  document.getElementById("porcentajeIgv").value = "18";
  document.getElementById("observaciones").value = "";

  const tbody = document.getElementById("itemsCotizacionBody");
  tbody.innerHTML = "";
  agregarItem();
  recalcularResumen();
}

function escaparHtml(valor) {
  return String(valor)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}
