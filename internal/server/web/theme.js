"use strict";
// Not deferred: it runs before the page is drawn, so a chosen theme never flashes the other one first.
try { const t = localStorage.getItem("garret.theme"); if (t === "light" || t === "dark") document.documentElement.dataset.theme = t; } catch (e) { /* follows the system */ }
