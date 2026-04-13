// SPDX-License-Identifier: Apache-2.0

// A mirror of every system that Netboot knows, so that no test in a browser asks anybody else for one. It has whatever file
// it is asked for. Of those of Debian it sends only the first half: a test can look at a system that is on its way for as
// long as it likes.
import { Buffer } from "node:buffer";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";

const file = Buffer.alloc(100_000, "Some of a system. ");

const mirror = http.createServer((request, response) => {
  response.setHeader("Content-Length", file.length);
  if (request.method === "HEAD") response.end();
  else if (request.url.startsWith("/deb.debian.org/")) response.write(file.subarray(0, file.length / 2));
  else response.end(file);
});

// startMirror gives what a server needs as its catalogue.yaml to go there in place of the real ones.
export async function startMirror() {
  await new Promise((resolve) => mirror.listen(0, "127.0.0.1", resolve));
  const known = path.resolve(import.meta.dirname, "../../services/catalogue/catalogue.yaml");
  return fs.readFileSync(known, "utf8").replaceAll("https://", `http://127.0.0.1:${mirror.address().port}/`);
}
