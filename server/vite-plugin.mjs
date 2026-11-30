import { nuvioMiddleware } from './nuvio.mjs';

export default function nuvioPlugin() {
  return {
    name: 'movio-nuvio-adapter',
    configureServer(server) { server.middlewares.use(nuvioMiddleware); },
    configurePreviewServer(server) { server.middlewares.use(nuvioMiddleware); }
  };
}
