# GOAT_SOURCE

Every provider script listed in `manifest.json` lives here, so the manifest never points at a file that disappeared
from someone else's repository. `manifest.json` refers to these files as `GOAT_SOURCE/<name>.js`, which the app
resolves against this repository's raw URL.

The scripts are unmodified copies of their upstream providers (except `vidbolt.js`, which is written for Movio).
To refresh one, download the upstream file again and replace the copy. Keep the file name unchanged so the manifest
entry keeps working.

| File | Upstream source |
| --- | --- |
| `freekz.js` | `TheARCreactorGUY/Plugins` → `providers/freekz.js` |
| `bingr.js` | `TheARCreactorGUY/Plugins` → `providers/bingr.js` |
| `7movies.js` | `TheARCreactorGUY/Plugins` → `providers/7movies.js` |
| `ctgmovies.js` | `D3adlyRocket/All-in-One-Nuvio` → `providers/ctgmovies.js` |
| `castle.js` | `yoruix/nuvio-providers` → `providers/castle.js` |
| `fmovies.js` | `TheARCreactorGUY/Plugins` → `providers/fmovies.js` |
| `desiflix.js` | `D3adlyRocket/All-in-One-Nuvio` → `providers/desiflix.js` |
| `4khdhub.js` | `TheARCreactorGUY/Plugins` → `providers/4khdhub.js` |
| `hdhub4u.js` | `TheARCreactorGUY/Plugins` → `providers/hdhub4u.js` |
| `vidlink.js` | `yoruix/nuvio-providers` → `providers/vidlink.js` |
| `streamflix.js` | `yoruix/nuvio-providers` → `providers/streamflix.js` |
| `moviesdrive.js` | `yoruix/nuvio-providers` → `providers/moviesdrive.js` |
| `vidbolt.js` | Written for Movio (talks to the VidBolt embed API directly) |
