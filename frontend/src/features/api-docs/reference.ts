// SPDX-License-Identifier: Apache-2.0

import type { Role } from "@/content/roles";

import text from "../../../../docs/api.md?raw";

// The reference of the API, cut into parts for a page. It is written down in docs/api.md and nowhere else, and a test of the
// server keeps that true. Only what is used there is known here, and the tests notice when that file has something new.

export interface Words {
  kind: "plain" | "code" | "strong" | "link";
  text: string;
  to?: string; // of a link: #something in here, or an address
}

// Asked is what the server can be asked for, and who may.
export interface Asked {
  method: string;
  path: string; // without /api/v1
  role: Role;
  says: Words[];
}

// Example is a request as it is sent. Only the ones that change something have a body, in JSON.
export interface Example {
  method: string;
  path: string; // with /api/v1
  body?: string;
}

export type Block =
  | { kind: "text"; words: Words[] }
  | { kind: "warning"; words: Words[] }
  | { kind: "list"; items: Words[][] }
  | { kind: "requests"; all: Asked[] }
  | { kind: "table"; head: string[]; rows: Words[][][] }
  | { kind: "example"; example: Example }
  | { kind: "code"; language: string; text: string };

export interface Chapter {
  id: string; // as in the address of the page
  name: string;
  tiles: { title?: string; id?: string; blocks: Block[] }[];
}

// Where the server is in the examples, which is not where whoever reads them has it.
const EXAMPLE_SERVER = "http://10.20.0.5:8080";
const REPOSITORY = "https://github.com/gonetboot/netboot";

// slug is what GitHub makes of a title, so that a link in the file leads to the same place on both.
const slug = (title: string): string =>
  title
    .toLowerCase()
    .replace(/[^\p{L}\p{N} -]/gu, "")
    .replaceAll(" ", "-");

const MARKS = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)]+)\)/g;

export function wordsOf(line: string): Words[] {
  const all: Words[] = [];
  const plain = (words: string): void => void (words && all.push({ kind: "plain", text: words }));
  let at = 0;
  for (const mark of line.matchAll(MARKS)) {
    plain(line.slice(at, mark.index));
    const [whole, code, strong, link, to] = mark;
    if (code) all.push({ kind: "code", text: code });
    else if (strong) all.push({ kind: "strong", text: strong });
    else all.push({ kind: "link", text: link!.replaceAll("`", ""), to: to!.replace("../README.md", REPOSITORY) });
    at = mark.index + whole.length;
  }
  plain(line.slice(at));
  return all;
}

const cellsOf = (row: string): string[] =>
  row
    .slice(1, -1)
    .split("|")
    .map((cell) => cell.trim());

function tableOf(lines: string[]): Block {
  const [head, , ...rows] = lines.map(cellsOf);
  if (head![1] !== "At least") return { kind: "table", head: head!, rows: rows.map((row) => row.map(wordsOf)) };
  return {
    kind: "requests",
    all: rows.map(([request, role, says]) => {
      const [method, path] = request!.replaceAll("`", "").split(" ");
      return { method: method!, path: path!, role: role as Role, says: wordsOf(says!) };
    }),
  };
}

// A command that only reads is the same request as any other, and can be shown in the same ways.
const READS = /^curl --header "Authorization: Bearer \$TOKEN" (\S+)$/;

function codeOf(language: string, text: string, server: string): Block {
  if (language === "http") {
    const [request, , ...body] = text.split("\n");
    const [method, path] = request!.split(" ");
    return { kind: "example", example: { method: method!, path: path!, body: body.join("\n") } };
  }
  const reads = READS.exec(text)?.[1];
  if (reads) return { kind: "example", example: { method: "GET", path: reads.replace(EXAMPLE_SERVER, "") } };
  return { kind: "code", language, text: text.replaceAll(EXAMPLE_SERVER, server) };
}

// chaptersOf reads the file, for a server at an address.
export function chaptersOf(markdown: string, server: string): Chapter[] {
  const lines = markdown.split("\n");
  const chapters: Chapter[] = [];
  let at = 0;
  // while takes the lines from here on that are of a kind.
  const take = (is: (line: string) => boolean): string[] => {
    const from = at;
    while (at < lines.length && is(lines[at]!)) at++;
    return lines.slice(from, at);
  };
  const add = (block: Block): void => void chapters.at(-1)?.tiles.at(-1)!.blocks.push(block);

  while (at < lines.length) {
    const line = lines[at]!;
    if (!line) {
      at++;
    } else if (line.startsWith("#")) {
      const title = line.replace(/^#+ /, "");
      if (line.startsWith("## ")) chapters.push({ id: slug(title), name: title, tiles: [{ blocks: [] }] });
      if (line.startsWith("### ")) chapters.at(-1)!.tiles.push({ title, id: slug(title), blocks: [] });
      at++;
    } else if (line.startsWith("```")) {
      at++;
      const code = take((one) => one !== "```").join("\n");
      add(codeOf(line.slice(3), code, server));
      at++;
    } else if (line.startsWith("|")) {
      const table = tableOf(take((one) => one.startsWith("|")));
      add(table);
      // What can be asked for stands by itself, and what there is to know of it comes after.
      if (table.kind === "requests") chapters.at(-1)!.tiles.push({ blocks: [] });
    } else if (line.startsWith(">")) {
      const [, ...words] = take((one) => one.startsWith(">")).map((one) => one.slice(2));
      add({ kind: "warning", words: wordsOf(words.join(" ")) });
    } else if (line.startsWith("- ")) {
      const items = take((one) => /^(- | {2})/.test(one)).join("\n");
      const each = items.slice(2).split("\n- ");
      add({ kind: "list", items: each.map((item) => wordsOf(item.replaceAll("\n  ", " "))) });
    } else {
      add({ kind: "text", words: wordsOf(take((one) => one !== "" && !/^(```|\||>|- )/.test(one)).join(" ")) });
    }
  }
  for (const chapter of chapters) chapter.tiles = chapter.tiles.filter(({ blocks }) => blocks.length);
  return chapters;
}

export const reference = (server: string): Chapter[] => chaptersOf(text, server);
