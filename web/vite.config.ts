import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import { paraglideVitePlugin } from '@inlang/paraglide-js';
import { tanstackRouter } from '@tanstack/router-plugin/vite';
import react from '@vitejs/plugin-react';
import { redact } from '@tanstack/redact/vite';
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
  plugins: [
    // Messages live in messages/<locale>.json and compile to src/paraglide.
    // Only Traditional Chinese for now; the locale a visitor gets is kept in
    // the browser, then their language, then zh-TW.
    paraglideVitePlugin({
      project: './project.inlang',
      outdir: './src/paraglide',
      strategy: ['localStorage', 'preferredLanguage', 'baseLocale'],
    }),
    tanstackRouter({ target: 'react', autoCodeSplitting: true }),
    react(),
    redact(),
    tailwindcss(),
    keepDist,
  ],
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
    // Fonts stay files: the server's CSP allows fonts only from 'self', not
    // the data: URLs Vite would inline the smallest Noto Sans TC subsets as.
    assetsInlineLimit: (file) => (file.endsWith('.woff2') || file.endsWith('.woff') ? false : undefined),
  },
  fmt: {
    ignorePatterns: ['dist/**', 'src/routeTree.gen.ts', 'src/paraglide/**'],
    singleQuote: true,
    printWidth: 120,
  },
  lint: {
    ignorePatterns: ['dist/**', 'src/routeTree.gen.ts', 'src/api/schema.gen.ts', 'src/paraglide/**'],
    options: { typeAware: true, typeCheck: true },
  },
});
