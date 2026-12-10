// API del módulo. La sesión se envía mediante la cookie administrada por Team Support.
const COTIZACIONES_ROOT = document.getElementById("cotizaciones-root");
const API_BASE_URL = (COTIZACIONES_ROOT?.dataset.apiBase || "/admin/cotizaciones/api").replace(/\/$/, "");
