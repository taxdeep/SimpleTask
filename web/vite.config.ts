import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The Go backend listens on 8081 by default (override with LISTEN_ADDR). In dev
// Vite serves the SPA on 5173 and proxies /api to the backend so cookies are
// same-origin. In production the Go server serves the built SPA directly.
const apiPort = process.env.VITE_API_PORT || '8081'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: `http://192.168.2.97:8081`,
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
