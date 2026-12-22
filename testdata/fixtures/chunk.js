"use strict";
const apiBase = "/api/v2";
async function loadItems(page) {
  const res = await fetch(`${apiBase}/items?page=${page}`);
  return res.json();
}
const routes = {
  user: (id) => `/users/${id}`,
  order: (id) => `/orders/${id}/invoice`,
  health: "https://example.com/healthz",
};
import("./lazy-admin.js");
export { loadItems, routes };
