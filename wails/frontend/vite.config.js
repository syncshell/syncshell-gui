import preact from '@preact/preset-vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [preact()],
  // Keeps dist/.gitkeep, which lets go:embed work before the first build.
  build: { emptyOutDir: false, rollupOptions: { output: {
    entryFileNames: 'app.js', assetFileNames: 'app[extname]',
  } } },
});
