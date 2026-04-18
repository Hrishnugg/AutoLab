import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from 'path'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  test: {
    environment: 'jsdom',
    // Playwright specs under web/e2e are run by `npm run e2e`, not vitest.
    // Exclude the directory so vitest doesn't try to import @playwright/test
    // (which rejects test.describe() outside its own runner).
    exclude: ['node_modules', 'dist', 'e2e'],
  },
})
