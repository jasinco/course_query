import solid from '@solidjs/vite-plugin';
import {defineConfig} from 'vite';
import {viteSingleFile} from 'vite-plugin-singlefile';

// `pnpm dev` takes the courses and the API from a planner that is running, on another port if PLANNER says so.
const planner = {target: process.env.PLANNER ?? 'http://127.0.0.1:8765', changeOrigin: true};

export default defineConfig({
  // One file, because the Go program embeds it and because a browser does not load modules from file:// addresses.
  plugins: [solid(), viteSingleFile()],
  // The styles use light-dark(), which an older target would rewrite.
  build: {target: 'esnext', emptyOutDir: false},
  server: {proxy: {'/api': planner, '/courses.js': planner}},
});
