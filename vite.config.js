import { defineConfig } from 'vite';
import nuvioPlugin from './server/vite-plugin.mjs';
export default defineConfig({ base: './', server: { port: 5173 }, plugins: [nuvioPlugin()] });
