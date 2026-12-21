import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

// One file with everything inside: internal/ui embeds it, and it also works when
// opened from a disk or served by any web server.
export default defineConfig({
  plugins: [vue(), viteSingleFile()],
  build: { outDir: "../internal/ui/dist", emptyOutDir: true },
});
