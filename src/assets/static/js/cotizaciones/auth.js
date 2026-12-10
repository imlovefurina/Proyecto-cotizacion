// Puente con la sesión de Team Support. Este módulo no almacena JWT ni crea sesiones propias.
function usuarioActual() {
  const root = document.getElementById("cotizaciones-root");
  if (!root) return null;
  return { nombre: root.dataset.userName || "", rol: root.dataset.userRole || "" };
}

function obtenerHeaders() {
  const headers = { "Content-Type": "application/json", "Accept": "application/json" };
  // Si Team Support expone un token CSRF en meta, se reenvía sin acoplar el módulo a su implementación.
  const csrf = document.querySelector('meta[name="csrf-token"]')?.content;
  if (csrf) headers["X-CSRF-Token"] = csrf;
  return headers;
}

function cerrarSesion() {
  // El middleware de Team Support decide la redirección al login cuando se recarga la vista protegida.
  window.location.reload();
}

function mostrarEstadoAuth(mensaje, esError = false) {
  const el = document.getElementById("estadoAuth");
  if (!el) return;
  el.textContent = mensaje;
  el.dataset.error = esError ? "true" : "false";
}

(function sincronizarUsuarioModulo() {
  const u = usuarioActual();
  const el = document.getElementById("sesionInfo");
  if (el && u) el.textContent = `${u.nombre} (${u.rol})`;
  if (u && u.rol !== "Administrador") {
    document.querySelectorAll("[data-solo-admin]").forEach((e) => (e.hidden = true));
  }
})();
