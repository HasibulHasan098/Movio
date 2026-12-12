const https = require('https');
const http = require('http');

function get(url, timeout) {
  return new Promise((res, rej) => {
    const mod = url.startsWith('https') ? https : http;
    const req = mod.get(url, {
      headers: {
        'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36',
        'Accept': 'application/json,text/html'
      },
      timeout: timeout || 10000
    }, r => {
      let d = '';
      r.on('data', c => d += c);
      r.on('end', () => res({ s: r.statusCode, h: r.headers, b: d }));
    });
    req.on('error', e => rej(e));
    req.on('timeout', () => { req.destroy(); rej(new Error('timeout')); });
  });
}

const MANIFEST_URLS = [
  'https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json',
  'https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json',
  'https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json',
];

(async () => {
  for (const url of MANIFEST_URLS) {
    try {
      const r = await get(url);
      if (r.s === 200) {
        const m = JSON.parse(r.b);
        console.log('\n=== ' + url.split('/').slice(-3,-1).join('/') + ' ===');
        console.log('Name:', m.name);
        console.log('Scrapers:', m.scrapers ? m.scrapers.length : 'none');
        if (m.scrapers) {
          m.scrapers.forEach(s => {
            console.log('  -', s.id, '|', s.name, '| types:', (s.supportedTypes||[]).join(','));
          });
        }
      } else {
        console.log(url, '-> HTTP', r.s);
      }
    } catch (e) {
      console.log(url, '-> ERR', e.message);
    }
  }
})();
