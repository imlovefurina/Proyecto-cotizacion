// La administración de permisos se realiza mediante fragmentos HTML de HTMX.
// Los usuarios y sus contraseñas pertenecen exclusivamente a Team Support.
(function () {
  if (document.documentElement.dataset.cotizacionesUsuariosListener === "true") return;
  document.documentElement.dataset.cotizacionesUsuariosListener = "true";
  document.body.addEventListener("htmx:responseError", (event) => {
    const status = event.detail?.xhr?.status;
    if (status === 401) { window.location.reload(); return; }
    const target = document.getElementById("mensajeUsuarios");
    if (target) target.textContent = status === 403
      ? "No tienes permisos para administrar estos accesos."
      : `No se pudo completar la operación (HTTP ${status || "desconocido"}).`;
  });
  document.body.addEventListener("htmx:afterRequest", (event) => {
    if (!event.detail?.successful) return;
    const target = document.getElementById("mensajeUsuarios");
    if (target) target.textContent = "Permisos actualizados.";
  });
})();
