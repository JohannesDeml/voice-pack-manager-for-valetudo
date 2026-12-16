import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// During development the Vite server (port 5173) serves the UI with hot
// reload and passes API calls to the Go server (`just dev`). In a release
// the Go server serves the built files from dist/ itself.
export default defineConfig({
  plugins: [svelte()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: { '/api': { target: 'http://localhost:8737', changeOrigin: false } },
  },
  build: { outDir: 'dist', emptyOutDir: true },
});
