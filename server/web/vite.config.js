import { svelte } from '@sveltejs/vite-plugin-svelte'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [svelte()],
  // The server's content policy only allows files it serves itself.
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://localhost:7777' } },
})
