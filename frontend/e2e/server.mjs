// SPDX-License-Identifier: Apache-2.0

// The server that the tests in a browser use, on a new database, in a folder that is not there any more afterwards:
// node server.mjs 127.0.0.1:28082 [the file of a company]. Playwright starts one for each browser (playwright.config.ts)
// and stops it, and so does a test that needs one of its own (ownServer in test.ts).
import { spawn } from "node:child_process";
import { once } from "node:events";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { createInterface } from "node:readline";

import { startMirror } from "./mirror.mjs";

// Machines on the network of this computer must never hear from a test, and this one never answers them.
const binary = path.resolve(import.meta.dirname, "../../build/bin/netboot-for-tests");
if (!fs.existsSync(binary)) {
  console.error("There is no build/bin/netboot-for-tests. make build-for-tests makes it.");
  process.exit(1);
}

const [, , addr, company] = process.argv;
const folder = fs.mkdtempSync(path.join(os.tmpdir(), "netboot-e2e-"));

// Whichever of the two that this starts ends first, the other one ends as well. The folder goes after the last of them,
// because a server still writes to it while it stops.
const running = new Set();
let outcome;
function run(...what) {
  const one = spawn(...what);
  running.add(one);
  one.on("exit", (code) => {
    outcome ??= code ?? 0;
    running.delete(one);
    for (const other of running) other.kill();
    if (running.size > 0) return;
    fs.rmSync(folder, { recursive: true, force: true });
    process.exit(outcome);
  });
  return one;
}
for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => running.forEach((one) => one.kill(signal)));

// Who vouches for people that have no password here, for a server that is to know somebody like that. How to ask them is
// written to a file. They last for as long as their input does, which ends with this. Two of them are told where a browser
// finds the server, and none asks it anything before somebody signs in.
if (company) {
  const providers = run("go", ["run", "./testsupport/providers", `http://${addr}`], {
    cwd: path.resolve(import.meta.dirname, "../.."),
    stdio: ["pipe", "pipe", "inherit"],
  });
  const [told] = await once(createInterface(providers.stdout), "line");
  fs.mkdirSync(path.dirname(company), { recursive: true });
  fs.writeFileSync(company, told);
}

fs.mkdirSync(path.join(folder, "data"));
const { catalogue, newest } = await startMirror();
fs.writeFileSync(path.join(folder, "data", "catalogue.yaml"), catalogue);
const { PATH, HOME, TMPDIR } = process.env; // and nothing of what is set for a server of one's own
run(binary, { cwd: folder, stdio: "inherit", env: { PATH, HOME, TMPDIR, ADDR: addr, NEWEST_LIST: newest } });
