// SPDX-License-Identifier: Apache-2.0

// A mirror of every system that Netboot knows, so that no test in a browser asks anybody else for one. It has whatever file
// it is asked for. Of those of Debian it sends only the first half: a test can look at a system that is on its way for as
// long as it likes. It has a list as well that is newer than the one that Netboot comes with, and knows one more system.
import { Buffer } from "node:buffer";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { gzipSync } from "node:zlib";

const known = fs.readFileSync(path.resolve(import.meta.dirname, "../../services/catalogue/catalogue.yaml"), "utf8");
const oracle = `  - {id: oracle, name: Oracle Linux, releases: [{version: "10", arches: [x86_64]}]}\n`;
const newest = known.replace(/^updated: .*$/m, "updated: 2099-01-01").replace(/^families:\n/m, `$&${oracle}`);
const file = Buffer.alloc(100_000, "Some of a system. ");

// The bootloaders that Secure Boot takes come in an archive, each behind a head of 512 bytes that says how it is called.
const archive = "ipxeboot.tar.gz";
const inside = known.matchAll(/ipxeboot\.tar\.gz#(\S+)/g).map(([, name]) => {
  const head = Buffer.alloc(512);
  const says = (from, text) => head.write(text, from);
  says(0, name);
  says(100, "0000644");
  says(124, file.length.toString(8).padStart(11, "0"));
  says(148, " ".repeat(8));
  says(156, "0");
  says(257, "ustar\x0000");
  const sum = head.reduce((all, byte) => all + byte); // with nothing yet where it is written
  says(148, `${sum.toString(8).padStart(6, "0")}\0`);
  return Buffer.concat([head, file, Buffer.alloc(512 - (file.length % 512))]);
});
const packed = gzipSync(Buffer.concat([...inside, Buffer.alloc(1024)]));

const mirror = http.createServer((request, response) => {
  const sent = request.url.endsWith(archive) ? packed : request.url === "/newest.yaml" ? Buffer.from(newest) : file;
  response.setHeader("Content-Length", sent.length);
  if (request.method === "HEAD") response.end();
  else if (request.url.startsWith("/deb.debian.org/")) response.write(sent.subarray(0, sent.length / 2));
  else response.end(sent);
});

// startMirror gives what a server needs as its catalogue.yaml to go there in place of the real ones, and where the newest
// list is.
export async function startMirror() {
  await new Promise((resolve) => mirror.listen(0, "127.0.0.1", resolve));
  const here = `http://127.0.0.1:${mirror.address().port}/`;
  return { catalogue: known.replaceAll("https://", here), newest: `${here}newest.yaml` };
}
