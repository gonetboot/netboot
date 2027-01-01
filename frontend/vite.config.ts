// SPDX-License-Identifier: Apache-2.0

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, URL } from "node:url";

import vue from "@vitejs/plugin-vue";
import { defineConfig, type Plugin } from "vite";

// The build goes straight into the server's tree, which takes it in with go:embed all:spa. That needs a file to be
// there, so a fresh checkout has a .gitkeep. Emptying the folder for a build removes it, and this puts it back.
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

const LICENSES = "licenses.txt";

// What others have made is passed on with their terms. Vite writes down those of the scripts that it takes in, but
// does not see what only the styles take: the letters and the icons. So this adds every dependency that is missing.
function licensesOfTheRest(outDir: string): Plugin {
  const read = (...of: string[]) => fs.readFileSync(path.join(...of), "utf8");
  const dependencies = path.join(import.meta.dirname, "node_modules");
  return {
    name: "licenses-of-the-rest",
    apply: "build",
    writeBundle() {
      const listed = read(outDir, LICENSES);
      const bare = /\n## (.+)\n(?:\n## |$)/.exec(listed);
      if (bare) throw new Error(`${bare[1]} has no licence with it`);
      for (const name of Object.keys(JSON.parse(read(import.meta.dirname, "package.json")).dependencies)) {
        if (listed.includes(`\n## ${name} - `)) continue;
        const { version, license } = JSON.parse(read(dependencies, name, "package.json"));
        const text = read(dependencies, name, "LICENSE").trim();
        fs.appendFileSync(path.join(outDir, LICENSES), `\n## ${name} - ${version} (${license})\n\n${text}\n`);
      }
    },
  };
}

const OUT_DIR = path.resolve(import.meta.dirname, "../build/spa");

export default defineConfig(({ mode }) => ({
  base: "/",
  plugins: [vue(), keepEmbedDirectory(OUT_DIR), licensesOfTheRest(OUT_DIR)],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  css: {
    preprocessorOptions: {
      scss: {
        // Bootstrap 5.3's Sass still uses @import and global functions. That is Bootstrap's to change.
        silenceDeprecations: ["import", "global-builtin", "color-functions", "if-function"],
        quietDeps: true,
      },
    },
  },
  build: {
    outDir: OUT_DIR,
    emptyOutDir: true,
    sourcemap: mode !== "production",
    license: { fileName: LICENSES },
    rolldownOptions: {
      output: {
        // What is in a file is in its name, so the server has browsers keep everything under assets/ for a year.
        entryFileNames: "assets/js/[hash].js",
        chunkFileNames: "assets/js/[hash].js",
        assetFileNames: (info) => {
          const name = info.names?.[0] ?? "";
          if (name.endsWith(".css")) return "assets/css/[hash][extname]";
          if (/\.(woff2?|ttf)$/.test(name)) return "assets/fonts/[hash][extname]";
          return "assets/img/[hash][extname]";
        },
      },
    },
  },
  server: {
    port: 5173,
    fs: { allow: [import.meta.dirname, path.resolve(import.meta.dirname, "../docs")] }, // one page is made of api.md
    // One origin, as when the server serves the interface itself: a request needs no address, and no other site is
    // let in for the sake of development. What machines ask for is there too, for a person to try.
    proxy: Object.fromEntries(
      ["/api", "/health", "/boot.ipxe", "/autoinstall/", "/install/", "/media/"].map((path) => [
        path,
        "http://127.0.0.1:8080",
      ]),
    ),
  },
}));
