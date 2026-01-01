import { fileURLToPath, URL } from "node:url";
import fs from "node:fs";
import path from "node:path";
import { defineConfig, type Plugin } from "vite";
import vue from "@vitejs/plugin-vue";

// emptyOutDir wipes build/spa on every build, and that directory has to contain
// a tracked .gitkeep: //go:embed all:spa needs at least one file to embed, so a
// clean checkout without it does not compile at all. Restoring the file after
// the bundle is written keeps builds clean without breaking the checkout.
function keepEmbedDirectory(outDir: string): Plugin {
  return {
    name: "keep-embed-directory",
    apply: "build",
    closeBundle() {
      fs.mkdirSync(outDir, { recursive: true });
      fs.writeFileSync(path.join(outDir, ".gitkeep"), "");
    },
  };
}

const OUT_DIR = path.resolve(import.meta.dirname, "../build/spa");

export default defineConfig(({ mode }) => ({
  plugins: [vue(), keepEmbedDirectory(OUT_DIR)],

  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },

  css: {
    preprocessorOptions: {
      scss: {
        // Bootstrap 5.3 is still written against the old Sass module system and
        // emits several hundred deprecation warnings on every build. They are
        // upstream's to fix and there is nothing actionable here, so they are
        // silenced rather than left to bury a warning that does matter.
        // Revisit when Bootstrap moves to @use.
        silenceDeprecations: ["import", "global-builtin", "color-functions"],
        quietDeps: true,
      },
    },
  },

  build: {
    // Straight into the Go tree. //go:embed cannot reach outside its own
    // package directory, so the built assets have to land beside build/embed.go
    // rather than in a dist/ here that something then copies — a copy step is a
    // step that can be skipped, and skipping it produces a binary that builds
    // cleanly and serves a 404.
    outDir: OUT_DIR,
    emptyOutDir: true,
    sourcemap: mode !== "production",

    rollupOptions: {
      output: {
        // Content-hashed names, which is what lets the Go side serve everything
        // under assets/ with a one-year immutable cache.
        entryFileNames: "assets/js/[hash].js",
        chunkFileNames: "assets/js/[hash].js",
        assetFileNames: (assetInfo) => {
          const name = assetInfo.names?.[0] ?? "";
          if (name.endsWith(".css")) return "assets/css/[hash][extname]";
          if (/\.(woff2?|ttf|eot)$/.test(name)) return "assets/fonts/[hash][extname]";
          if (/\.(png|jpe?g|gif|svg|webp|ico)$/.test(name)) return "assets/img/[hash][extname]";
          return "assets/[hash][extname]";
        },
      },
    },
  },

  server: {
    port: 5173,
    // Same origin in development as in production, so there is no CORS to
    // configure and the API client needs no base URL.
    proxy: {
      "/api": "http://127.0.0.1:8080",
      "/health": "http://127.0.0.1:8080",
    },
  },
}));
