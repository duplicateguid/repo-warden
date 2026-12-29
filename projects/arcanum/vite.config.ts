import { defineConfig } from 'vite'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { chunkFor } from './src/tooling/chunks'
import { precompress } from './src/tooling/precompress'

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    precompress(),
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },

  build: {
    // Output to internal/server/dist for Go embedding
    outDir: 'internal/server/dist',
    emptyOutDir: true,
    target: 'es2022',
    rollupOptions: {
      output: {
        manualChunks: chunkFor,
      },
    },
  },

  server: {
    // Proxy API requests to Go backend during development. The daemon serves TLS
    // only — plain http://localhost:8420 answers 400 ("HTTP request to an HTTPS
    // server"), which vite surfaces as a failed fetch and the app quietly renders
    // its mock fallback, so dev mode looks alive while showing nothing real.
    // `secure: false` because the daemon uses a self-signed local certificate.
    proxy: {
      '/api': {
        target: 'https://localhost:8420',
        changeOrigin: true,
        secure: false,
      },
    },
  },

  assetsInclude: ['**/*.svg', '**/*.csv'],
})
