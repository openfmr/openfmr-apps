import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  build: { assetsInlineLimit: 0, modulePreload: { polyfill: false } }, // nothing inline, so the page rules can stay strict
  server: { host: '127.0.0.1', port: 5173, proxy: Object.fromEntries(['/api', '/theme', '/icon'].map((path) => [path, { target: 'http://127.0.0.1:8091', changeOrigin: true }])) },
})
