import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'

// Separate root, port and output: never serves the app or proxies business APIs.
export default defineConfig({
  root: fileURLToPath(new URL('.', import.meta.url)),
  publicDir: fileURLToPath(new URL('../../public', import.meta.url)),
  resolve: { alias: { '@': fileURLToPath(new URL('../../src', import.meta.url)) } },
  plugins: [vue()],
  server: { host: '0.0.0.0', port: 5174, strictPort: true },
  build: { outDir: '../../node_modules/.cache/knowledge-flow-preview', emptyOutDir: true },
})
