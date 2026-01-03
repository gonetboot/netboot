// SPDX-License-Identifier: Apache-2.0

// The server that the tests in a browser use: the one that make build has built, on a new database, in a folder that is
// not there any more afterwards. Playwright starts it (playwright.config.ts) and stops it.
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const binary = path.resolve(import.meta.dirname, "../../build/bin/netboot");
if (!fs.existsSync(binary)) {
  console.error("There is no build/bin/netboot. make build makes it.");
  process.exit(1);
}

const folder = fs.mkdtempSync(path.join(os.tmpdir(), "netboot-e2e-"));
const { PATH, HOME, TMPDIR } = process.env; // and nothing of what is set for a server of one's own
const server = spawn(binary, { cwd: folder, stdio: "inherit", env: { PATH, HOME, TMPDIR, ADDR: process.argv[2] } });

for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => server.kill(signal));
server.on("exit", (code) => {
  fs.rmSync(folder, { recursive: true, force: true });
  process.exit(code ?? 0);
});
