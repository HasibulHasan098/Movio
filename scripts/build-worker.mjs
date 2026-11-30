/* Bundle the default Nuvio provider repos into the Worker at build time.
   Cloudflare Workers disallow eval/new Function at request time, so provider
   sources are wrapped as plain static JavaScript here instead. */
import { mkdir, writeFile } from 'node:fs/promises';
import { DEFAULT_SOURCES } from '../sources.js';

const entries = [];
for (const source of DEFAULT_SOURCES) {
  if (source.kind !== 'nuvio') continue;
  const manifest = await fetch(source.url).then(r => r.json());
  const base = source.url.replace(/\/manifest\.json.*$/, '');
  const scrapers = (manifest.scrapers || []).filter(x =>
    x.enabled !== false
    && (x.supportedTypes || []).some(t => t === 'tv' || t === 'movie')
  );
  for (const sc of scrapers) {
    const file = String(sc.filename || '').replace(/^\//, '');
    if (!file) continue;
    const url = `${base}/${file}`;
    const res = await fetch(url);
    if (!res.ok) {
      console.warn(`skip ${source.name}/${sc.id}: HTTP ${res.status}`);
      continue;
    }
    entries.push({ key: url, label: `${source.name} / ${sc.id}`, code: await res.text() });
  }
}

const header = `/* GENERATED FILE — do not edit. Run \`npm run build:worker\`. */
import * as cheerioMod from 'cheerio-without-node-native';
import CryptoJS from 'crypto-js';

const cheerio = cheerioMod.default || cheerioMod;
const silentConsole = { log() {}, info() {}, debug() {}, warn() {}, error() {} };
const requireShim = name => {
  const n = String(name || '');
  if (n === 'cheerio-without-node-native') return cheerio;
  if (n === 'crypto-js') return CryptoJS;
  if (n === 'crypto' || n === 'node:crypto') return globalThis.crypto || {};
  if (n === 'buffer' || n === 'node:buffer') return globalThis.Buffer ? { Buffer: globalThis.Buffer } : {};
  if (n === 'ws') return globalThis.WebSocket ? { WebSocket: globalThis.WebSocket, default: globalThis.WebSocket } : {};
  if (n === 'events' || n === 'node:events') return { EventEmitter: class EventEmitter { on(){} once(){} emit(){} off(){} removeListener(){} addListener(){} } };
  if (n === 'stream' || n === 'node:stream') return { Readable: class {}, Writable: class {}, Transform: class {}, PassThrough: class {} };
  if (n === 'util' || n === 'node:util' || n === 'util/types' || n === 'node:util/types') return { promisify: fn => fn, inherits: () => {}, types: {} };
  if (n === 'assert' || n === 'node:assert') return Object.assign(function assert() {}, { ok() {}, strictEqual() {} });
  if (n === 'zlib' || n === 'node:zlib') return {};
  if (n === 'http' || n === 'https' || n === 'node:http' || n === 'node:https' || n === 'net' || n === 'node:net' || n === 'tls' || n === 'node:tls' || n === 'http2' || n === 'node:http2' || n === 'diagnostics_channel' || n === 'node:diagnostics_channel' || n === 'async_hooks' || n === 'node:async_hooks' || n === 'timers' || n === 'node:timers') return {};
  return {};
};
export const PROVIDERS = Object.freeze({
`;
const body = entries.map(({ key, label, code }) =>
  `  /* ${label} */\n  ${JSON.stringify(key)}: (() => {\n    const module = { exports: {} };\n    const exports = module.exports;\n    const require = requireShim;\n    const console = silentConsole;\n${code}\n    return module.exports;\n  })(),\n`
).join('');
await mkdir(new URL('../worker/', import.meta.url), { recursive: true });
await writeFile(new URL('../worker/providers.generated.js', import.meta.url), `${header}${body}});\n`);
console.log(`Bundled ${entries.length} Nuvio providers into worker/providers.generated.js`);
