// SPDX-License-Identifier: Apache-2.0

// The server that the tests in a browser use: the one that make build has built, on a new database, in a folder that is
// not there any more afterwards. Playwright starts it (playwright.config.ts) and stops it.
import { spawn } from "node:child_process";
import { once } from "node:events";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { createInterface } from "node:readline";

import { startMirror } from "./mirror.mjs";

const binary = path.resolve(import.meta.dirname, "../../build/bin/netboot");
if (!fs.existsSync(binary)) {
  console.error("There is no build/bin/netboot. make build makes it.");
  process.exit(1);
}

const [, , addr, company] = process.argv;

// Who vouches for people that have no password here. They last for as long as their input does, which ends with this. Two
// of them are told where a browser finds the server, and none asks it anything before somebody signs in.
const providers = spawn("go", ["run", "./testsupport/providers", `http://${addr}`], {
  cwd: path.resolve(import.meta.dirname, "../.."),
  stdio: ["pipe", "pipe", "inherit"],
});
providers.on("exit", (code) => process.exit(code || 1));
const [settings] = await once(createInterface(providers.stdout), "line");
fs.mkdirSync(path.dirname(company), { recursive: true });
fs.writeFileSync(company, settings);

const folder = fs.mkdtempSync(path.join(os.tmpdir(), "netboot-e2e-"));
fs.mkdirSync(path.join(folder, "data"));
fs.writeFileSync(path.join(folder, "data", "catalogue.yaml"), await startMirror());
const { PATH, HOME, TMPDIR } = process.env; // and nothing of what is set for a server of one's own
// Machines on the network of this computer must never hear from a test. What is set here wins over whatever a page says.
const nobody = "127.0.0.1:0"; // a port that is free, where only this computer can ask
const env = {
  ADDR: addr,
  TFTP_ADDR: nobody,
  DHCP_ADDR: nobody,
  DHCP_PROXY_ADDR: nobody,
  MEDIA_ALLOW_LOOPBACK: "true", // which is where the mirror is
};
const server = spawn(binary, { cwd: folder, stdio: "inherit", env: { PATH, HOME, TMPDIR, ...env } });

for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => server.kill(signal));
server.on("exit", (code) => {
  fs.rmSync(folder, { recursive: true, force: true });
  process.exit(code ?? 0);
});
