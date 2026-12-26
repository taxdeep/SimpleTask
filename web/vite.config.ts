import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// In dev Vite serves the SPA on 5173 and proxies /api to a backend on this
// computer, so cookies are same-origin: port 8081 (the backend's LISTEN_ADDR),
// or VITE_API_PORT. Everything done in the dev page is written to that
// backend's database, so another server is used only when VITE_API_TARGET
// names it. In production the Go server serves the built SPA directly.
const target = process.env.VITE_API_TARGET || `http://127.0.0.1:${process.env.VITE_API_PORT || '8081'}`
if (!/^https?:\/\/(localhost|127\.0\.0\.1|\[::1\])(:|\/|$)/.test(target)) {
  console.warn(`\n  WARNING: /api goes to ${target}. What you do in the dev page changes the data there.\n`)
}

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target,
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    // Do not empty the output dir: on this machine the sandboxed delete of an
    // existing dist fails. Stale hashed chunks are harmless — the freshly
    // written index.html only references the new bundle.
    emptyOutDir: false,
  },
})
