import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [svelte()],
  // The files ship inside the app and load from disk, so splitting them up gains nothing.
  build: { chunkSizeWarningLimit: 1500 },
})
