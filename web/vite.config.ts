import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import { tanstackRouter } from '@tanstack/router-plugin/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite-plus';

// Go embeds web/dist, so the folder must exist (with a tracked placeholder)
// even before the first build. The build empties it; put the placeholder back.
const keepDist: Plugin = {
  name: 'hako-keep-dist',
  apply: 'build',
  closeBundle() {
    writeFileSync(resolve(import.meta.dirname, 'dist/.keep'), '');
  },
};

export default defineConfig({
  plugins: [tanstackRouter({ target: 'react', autoCodeSplitting: true }), react(), tailwindcss(), keepDist],
  resolve: {
    alias: { '@': resolve(import.meta.dirname, 'src') },
  },
  server: {
    // The Go server checks that Origin matches Host, so keep the browser's Host.
    proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false } },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  fmt: {
    ignorePatterns: ['dist/**', 'src/routeTree.gen.ts'],
    singleQuote: true,
    printWidth: 120,
  },
  lint: {
    ignorePatterns: ['dist/**', 'src/routeTree.gen.ts', 'src/api/schema.gen.ts'],
    options: { typeAware: true, typeCheck: true },
  },
});
