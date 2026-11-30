import http from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { nuvioMiddleware } from './server/nuvio.mjs';

const root = fileURLToPath(new URL('./dist/', import.meta.url));
const mime = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon'
};

const server = http.createServer((req, res) => {
  nuvioMiddleware(req, res, async () => {
    try {
      const url = new URL(req.url, 'http://localhost');
      const rel = decodeURIComponent(url.pathname).replace(/^\/+/, '') || 'index.html';
      const file = resolve(root, rel);
      if (!file.startsWith(root)) { res.writeHead(403); res.end('Forbidden'); return; }
      const body = await readFile(file);
      res.writeHead(200, { 'Content-Type': mime[extname(file)] || 'application/octet-stream' });
      res.end(body);
    } catch {
      try {
        const body = await readFile(resolve(root, 'index.html'));
        res.writeHead(200, { 'Content-Type': mime['.html'] });
        res.end(body);
      } catch {
        res.writeHead(404); res.end('Not found');
      }
    }
  });
});

const port = Number(process.env.PORT) || 5173;
server.listen(port, () => console.log(`Movio running at http://localhost:${port}`));
