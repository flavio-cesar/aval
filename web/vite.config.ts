import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import marca from '../marca/marca.json' with { type: 'json' }

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'marca',
      transformIndexHtml: (html) => html.replace(/%(\w+)%/g, (tudo, k: string) => (marca as Record<string, string>)[k] ?? tudo),
    },
  ],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { port: 5179, fs: { allow: ['..'] }, proxy: { '/api': { target: process.env.PAINEL ?? 'http://127.0.0.1:4798', changeOrigin: false } } },
  build: { target: 'es2022', assetsInlineLimit: 0 },
})
