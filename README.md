# Movio

Ad-free movies, series and anime discovery interface with Euthopiar-style source ranking and smart playback.

## Local development

```bash
npm install
npm run dev
```

Open `http://localhost:5173/`. The Node dev server provides the Nuvio provider proxy, probing, torrent and transcode APIs.

## One-Worker deployment

The static site and all `/api` routes are deployed together as a single Cloudflare Worker.

```bash
npm run build
npm run build:worker
npx wrangler@4 deploy --config worker/wrangler.toml
```

`npm run build:worker` fetches the default Nuvio provider files and generates `worker/providers.generated.js` as static JavaScript, because Workers disallow `eval`/`new Function` at request time. Custom source URLs added in Settings must be included in `DEFAULT_SOURCES` and regenerated to be available on the Worker.

Torrent and local-transcode endpoints return `501` on Workers; direct HTTP/HLS sources, provider execution, proxying, probing and SSE ranking work normally.

### GitHub Actions

`.github/workflows/deploy-worker.yml` builds and deploys on every push to `main`. Add these repository secrets:

- `CLOUDFLARE_API_TOKEN`
- `CLOUDFLARE_ACCOUNT_ID`

## Notes

- Metadata comes from Stremio Cinemeta and TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.
- Movio does not host or store media files; links are collected from configured providers.
