const trimSlash = value => String(value || '').replace(/\/+$/, '');
const configured = trimSlash(import.meta.env.VITE_API_BASE || window.__MOVIO_API_BASE__ || '');

export const API_BASE = configured;

export function apiUrl(path) {
  const p = String(path || '');
  if (/^https?:\/\//i.test(p)) return p;
  if (!p.startsWith('/')) return `${API_BASE}/${p}`;
  return `${API_BASE}${p}`;
}
