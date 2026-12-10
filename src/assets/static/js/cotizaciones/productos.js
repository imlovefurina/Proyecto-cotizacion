
let productosCache = [];
let productoEditandoId = null;

async function inicializarProductos() {
  const pagina = document.querySelector('[data-cotizaciones-page="productos"]');
  if (!pagina || pagina.dataset.inicializada === "true") return;
  pagina.dataset.inicializada = "true";
  document.getElementById("buscarProducto")?.addEventListener("input", renderizarTabla);
  document.getElementById("filtroCategoria")?.addEventListener("change", renderizarTabla);
  document.getElementById("filtroEstado")?.addEventListener("change", renderizarTabla);
  await recargarTodo();
}
document.addEventListener("DOMContentLoaded", inicializarProductos);
document.body.addEventListener("htmx:afterSwap", inicializarProductos);

async function recargarTodo() {
  await cargarCategorias();
  await cargarProductos();
}

function mostrarEstado(mensaje, esError = false) {
  const el = document.getElementById("mensajeEstado");
  if (!el) return;
  el.textContent = mensaje;
  el.style.color = esError ? "#dc2626" : "#15803d";
}

function extraerMensajeError(data, status) {
  if (status === 401) { cerrarSesion(); return "Tu sesión venció. Inicia sesión nuevamente."; }
  if (status === 403) return "Solo el administrador puede realizar esta acción.";
  if (data?.mensaje) return data.codigo ? `${data.mensaje} (Código: ${data.codigo})` : data.mensaje;
  if (data?.errors) return Object.values(data.errors).flat().join(" ");
  return data?.title || `Error HTTP ${status}`;
}

function escaparHtml(valor) {
  return String(valor ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

async function cargarCategorias() {
  try {
    const resp = await fetch(`${API_BASE_URL}/categorias?activo=true`, { headers: obtenerHeaders() });
    const data = resp.ok ? await resp.json() : { categorias: [] };
    const categorias = data.categorias ?? [];

    const opciones = categorias
      .map((c) => `<option value="${c.categoriaId}">${escaparHtml(c.nombre)}</option>`)
      .join("");

    document.getElementById("categoriaId").innerHTML = `<option value="">(Sin categoría)</option>${opciones}`;
    document.getElementById("filtroCategoria").innerHTML = `<option value="">Todas</option>${opciones}`;
  } catch (err) {
    mostrarEstado(`No se pudo conectar con la API: ${err.message}`, true);
  }
}

async function cargarProductos() {
  try {
    const resp = await fetch(`${API_BASE_URL}/productos`, { headers: obtenerHeaders() });

    if (!resp.ok) {
      productosCache = [];
      renderizarTabla();
      const data = await resp.json().catch(() => ({}));
      mostrarEstado(extraerMensajeError(data, resp.status), true);
      return;
    }

    productosCache = await resp.json();
    renderizarTabla();
  } catch (err) {
    mostrarEstado(`Error al listar productos: ${err.message}`, true);
  }
}

function renderizarTabla() {
  const tbody = document.getElementById("tablaProductosBody");
  const texto = document.getElementById("buscarProducto").value.trim().toLowerCase();
  const categoria = document.getElementById("filtroCategoria").value;
  const estado = document.getElementById("filtroEstado").value;

  const filtrados = productosCache.filter((p) => {
    const coincideTexto =
      !texto ||
      p.codigo.toLowerCase().includes(texto) ||
      p.nombre.toLowerCase().includes(texto);
    const coincideCategoria = !categoria || String(p.categoriaId) === categoria;
    const coincideEstado =
      !estado || (estado === "activos" ? p.activo : !p.activo);
    return coincideTexto && coincideCategoria && coincideEstado;
  });

  if (filtrados.length === 0) {
    tbody.innerHTML = `<tr><td colspan="7">No hay productos para mostrar.</td></tr>`;
    return;
  }

  tbody.innerHTML = filtrados
    .map(
      (p) => `
    <tr class="${p.activo ? "" : "inactivo"}">
      <td>${escaparHtml(p.codigo)}</td>
      <td>${escaparHtml(p.nombre)}</td>
      <td>${escaparHtml(p.categoriaNombre || "-")}</td>
      <td>${escaparHtml(p.unidadMedida)}</td>
      <td>${escaparHtml(p.moneda)} ${Number(p.precioReferencial).toFixed(2)}</td>
      <td>${p.activo ? "Activo" : "Inactivo"}</td>
      <td>
        <button type="button" class="secundario" onclick="editarProducto(${p.productoId})">Editar</button>
        <button type="button" class="secundario" onclick="cambiarPrecio(${p.productoId})">Precio</button>
        <button type="button" class="secundario" onclick="cambiarEstado(${p.productoId}, ${!p.activo})">
          ${p.activo ? "Desactivar" : "Activar"}
        </button>
      </td>
    </tr>`
    )
    .join("");
}

async function guardarProducto() {
  const codigo = document.getElementById("codigo").value.trim();
  const nombre = document.getElementById("nombre").value.trim();
  const precio = parseFloat(document.getElementById("precioReferencial").value);

  if (!codigo || !nombre) {
    mostrarEstado("El código y el nombre son obligatorios.", true);
    return;
  }
  if (Number.isNaN(precio) || precio < 0) {
    mostrarEstado("Ingresa un precio válido.", true);
    return;
  }

  const categoriaSel = document.getElementById("categoriaId").value;

  const payload = {
    categoriaId: categoriaSel ? Number(categoriaSel) : null,
    codigo,
    nombre,
    descripcion: document.getElementById("descripcion").value.trim() || null,
    unidadMedida: document.getElementById("unidadMedida").value.trim() || null,
    precioReferencial: precio,
    moneda: document.getElementById("moneda").value
  };

  const esEdicion = Boolean(productoEditandoId);
  const url = esEdicion
    ? `${API_BASE_URL}/productos/${productoEditandoId}`
    : `${API_BASE_URL}/productos`;

  try {
    const resp = await fetch(url, {
      method: esEdicion ? "PUT" : "POST",
      headers: obtenerHeaders(),
      body: JSON.stringify(payload)
    });
    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      mostrarEstado(extraerMensajeError(data, resp.status), true);
      return;
    }

    mostrarEstado(`Producto ${data.codigo || ""} guardado correctamente.`);
    limpiarFormulario();
    await cargarProductos();
  } catch (err) {
    mostrarEstado(`No se pudo conectar con la API: ${err.message}`, true);
  }
}

function editarProducto(id) {
  const p = productosCache.find((x) => x.productoId === id);
  if (!p) return;

  productoEditandoId = id;
  document.getElementById("tituloFormulario").textContent = `Editando producto ${p.codigo}`;
  document.getElementById("codigo").value = p.codigo;
  document.getElementById("nombre").value = p.nombre;
  document.getElementById("categoriaId").value = p.categoriaId ?? "";
  document.getElementById("unidadMedida").value = p.unidadMedida || "";
  document.getElementById("precioReferencial").value = Number(p.precioReferencial).toFixed(2);
  document.getElementById("moneda").value = p.moneda;
  document.getElementById("descripcion").value = p.descripcion || "";

  window.scrollTo({ top: 0, behavior: "smooth" });
}

async function cambiarPrecio(id) {
  const p = productosCache.find((x) => x.productoId === id);
  if (!p) return;

  const entradaBase = prompt(
    `Precio base SIN IGV para ${p.codigo} (${p.moneda}):`,
    Number(p.precioReferencial).toFixed(2)
  );
  if (entradaBase === null) return;

  const precioBase = parseFloat(entradaBase.replace(",", "."));
  if (Number.isNaN(precioBase) || precioBase < 0) {
    mostrarEstado("Precio base inválido.", true);
    return;
  }

  const entradaMargen = prompt(`% de margen para ${p.codigo} (0 si el precio ya es final):`, "0");
  if (entradaMargen === null) return;

  const margen = parseFloat(entradaMargen.replace(",", "."));
  if (Number.isNaN(margen) || margen < 0) {
    mostrarEstado("Margen inválido.", true);
    return;
  }
  // El IGV NO se suma aquí: la cotización lo calcula sobre la base imponible
  const precioFinal = Number((precioBase * (1 + margen / 100)).toFixed(2));

  try {
    const resp = await fetch(`${API_BASE_URL}/productos/${id}/precio`, {
      method: "PUT",
      headers: obtenerHeaders(),
      body: JSON.stringify({ precioReferencial: precioFinal })
    });
    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      mostrarEstado(extraerMensajeError(data, resp.status), true);
      return;
    }

    mostrarEstado(
      `Precio de ${data.codigo} actualizado (Base: ${precioBase.toFixed(2)}, Margen: ${margen}%): ` +
      `${Number(data.precioAnterior).toFixed(2)} → ${Number(data.precioNuevo).toFixed(2)} ${data.moneda} (sin IGV).`
    );
    await cargarProductos();
  } catch (err) {
    mostrarEstado(`No se pudo conectar con la API: ${err.message}`, true);
  }
}

async function cambiarEstado(id, activo) {
  try {
    const resp = await fetch(`${API_BASE_URL}/productos/${id}/estado`, {
      method: "PUT",
      headers: obtenerHeaders(),
      body: JSON.stringify({ activo })
    });
    const data = await resp.json().catch(() => ({}));

    if (!resp.ok) {
      mostrarEstado(extraerMensajeError(data, resp.status), true);
      return;
    }

    mostrarEstado(data.mensaje);
    await cargarProductos();
  } catch (err) {
    mostrarEstado(`No se pudo conectar con la API: ${err.message}`, true);
  }
}

function limpiarFormulario() {
  productoEditandoId = null;
  document.getElementById("tituloFormulario").textContent = "Nuevo producto (solo Administrador)";
  document.getElementById("codigo").value = "";
  document.getElementById("nombre").value = "";
  document.getElementById("categoriaId").value = "";
  document.getElementById("unidadMedida").value = "";
  document.getElementById("precioReferencial").value = "0";
  document.getElementById("moneda").value = "PEN";
  document.getElementById("descripcion").value = "";
}