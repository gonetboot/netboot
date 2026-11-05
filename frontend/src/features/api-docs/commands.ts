// SPDX-License-Identifier: Apache-2.0

import type { Chapter, Example } from "@/features/api-docs/reference";

// asCurl is a request as a command. curl sends what comes after --json as a POST, unless it is told otherwise.
export function asCurl({ method, path, body }: Example, server: string): string {
  const words = [`curl --header "Authorization: Bearer $TOKEN"`];
  if (body && method !== "POST") words.push(`--request ${method}`);
  if (body) words.push(`--json '${body.replaceAll("'", `'\\''`)}'`);
  return [...words, server + path].join(" \\\n  ");
}

// asTask is a request as a task for Ansible.
export function asTask(name: string, { method, path, body }: Example, server: string): string {
  const lines = [
    `- name: ${stringOf(name)}`,
    "  ansible.builtin.uri:",
    `    url: ${server}${path}`,
    ...(method === "GET" ? [] : [`    method: ${method}`]),
    "    headers:",
    `      Authorization: "Bearer {{ netboot_token }}"`,
  ];
  if (body) lines.push("    body_format: json", "    body:", ...yamlOf(JSON.parse(body) as object, "      "));
  if (method === "POST") lines.push("    status_code: [200, 201]");
  if (method === "GET") lines.push("  register: answer");
  return lines.join("\n");
}

// yamlOf writes what is in JSON as YAML, the way that people write it.
function yamlOf(value: object, indent: string): string[] {
  if (Array.isArray(value)) {
    return value.flatMap((item: unknown) => {
      if (!isFull(item)) return `${indent}- ${plainOf(item)}`;
      const [first, ...rest] = yamlOf(item, `${indent}  `);
      return [`${indent}- ${first!.trimStart()}`, ...rest];
    });
  }
  return Object.entries(value).flatMap(([key, item]: [string, unknown]) => {
    const name = `${indent}${stringOf(key)}:`;
    return isFull(item) ? [name, ...yamlOf(item, `${indent}  `)] : `${name} ${plainOf(item)}`;
  });
}

const isFull = (value: unknown): value is object =>
  typeof value === "object" && value !== null && Object.keys(value).length > 0;

const plainOf = (value: unknown): string => (typeof value === "string" ? stringOf(value) : JSON.stringify(value));

// A text needs its quotes where YAML would read something else, such as the 52:54:00:12:34:56 of a MAC, which is a number to
// some. Ansible fills in whatever is in {{ }}, and must not where that is for Netboot.
function stringOf(text: string): string {
  if (/^[a-z][\w ./-]*$/i.test(text) && !/^(true|false|yes|no|on|off|y|n|null)$/i.test(text)) return text;
  return `${/{[{%]/.test(text) ? "!unsafe " : ""}${JSON.stringify(text)}`;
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
