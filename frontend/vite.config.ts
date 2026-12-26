import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  // Подпапка, в которой лежит сайт: для GitHub Pages — BASE_PATH=/PocketSecretaryLLM/
  base: process.env.BASE_PATH ?? '/',
  plugins: [react()],
  server: {
    proxy: {
      // smart-task: OpenRouter до ~90 с + создание событий в Google — без увеличения таймаута
      // прокси/браузер часто рвёт соединение → Safari «Сетевое соединение потеряно», Chrome «Load failed».
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
        proxyTimeout: 300_000,
        timeout: 300_000,
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
