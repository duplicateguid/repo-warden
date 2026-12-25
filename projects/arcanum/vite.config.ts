import { defineConfig } from 'vite'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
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
    chunkSizeWarningLimit: 610,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules')) {
            if (id.includes('recharts') || id.includes('d3-')) {
              return 'charts';
            }
            if (id.includes('lucide-react')) {
              return 'icons';
            }
            if (id.includes('@xterm') || id.includes('xterm')) {
              return 'xterm';
            }
            if (id.includes('react-markdown') || id.includes('remark-') || id.includes('unified')
              || id.includes('micromark') || id.includes('mdast') || id.includes('unist')
              || id.includes('hast') || id.includes('devlop') || id.includes('ccount')
              || id.includes('character-') || id.includes('decode-named')
              || id.includes('property-information') || id.includes('space-separated')
              || id.includes('comma-separated') || id.includes('vfile') || id.includes('bail')
              || id.includes('trough') || id.includes('zwitch') || id.includes('stringify-entities')
              || id.includes('html-void-elements')) {
              return 'markdown';
            }
            // All other node_modules in one vendor chunk to avoid circular deps
            return 'vendor';
          }
        },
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
