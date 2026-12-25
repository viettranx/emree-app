import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Go embeds this folder. public/.gitkeep is copied back in, so the folder stays in git after a build.
  build: { outDir: 'page', emptyOutDir: true },
  // Tests read the ready workflows of the Go side. Without this they fail as soon as one of those files changes, because Vitest keeps the rest in its cache.
  server: { fs: { allow: ['.', '../internal/flow/nodes/ready'] } },
  test: { environment: 'jsdom', setupFiles: 'src/test/setup.ts', include: ['src/**/*.test.{ts,tsx}'], maxWorkers: 1 },
});
