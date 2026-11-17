// SPDX-License-Identifier: Apache-2.0

import type { Chapter, Example } from "@/features/api-docs/reference";

// asCurl is a request as a command. curl sends what comes after --json as a POST, unless it is told otherwise.
export function asCurl({ method, path, body }: Example, server: string): string {
  const words = [`curl --header "Authorization: Bearer $TOKEN"`];
  if (body && method !== "POST") words.push(`--request ${method}`);
  if (body) words.push(`--json '${body.replaceAll("'", `'\\''`)}'`);
  return [...words, server + path].join(" \\\n  ");
}

// nameOf is what an example does, as the list of requests says it: "Machines: add one".
export function nameOf({ method, path }: Example, chapters: Chapter[]): string {
  const asked = path.replace("/api/v1", "").replace(/\/\d+(?=\/|$)/g, "/:id");
  for (const { name, tiles } of chapters) {
    for (const block of tiles.flatMap(({ blocks }) => blocks)) {
      const found = block.kind === "requests" && block.all.find((one) => one.method === method && one.path === asked);
      if (!found) continue;
      const [says] = found.says
        .map(({ text }) => text)
        .join("")
        .split(/[.,:]/);
      return `${name}: ${says!.charAt(0).toLowerCase()}${says!.slice(1)}`;
    }
  }
  return `${method} ${path}`;
}
