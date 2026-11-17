// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { chaptersOf, reference, wordsOf, type Block, type Words } from "@/features/api-docs/reference";

import text from "../../../../../docs/api.md?raw";

const SERVER = "https://netboot.example.net";
const chapters = reference(SERVER);
const blocks = chapters.flatMap(({ tiles }) => tiles.flatMap((tile) => tile.blocks));

const said = (words: Words[]): string => words.map((word) => word.text).join("");
const letters = (words: string): string => words.replace(/[^\p{L}\p{N}]/gu, "");

// spelled is a block as it stands in the file, but for the marks in it.
function spelled(block: Block): string {
  switch (block.kind) {
    case "text":
    case "warning":
      return said(block.words);
    case "list":
      return block.items.map(said).join();
    case "requests":
      return `At least${block.all.map(({ method, path, role, says }) => method + path + role + said(says)).join()}`;
    case "table":
      return block.head.join() + block.rows.flatMap((row) => row.map(said)).join();
    case "example": {
      const { method, path, body } = block.example;
      if (body !== undefined) return method + path + body;
      return `curl --header "Authorization: Bearer $TOKEN" http://10.20.0.5:8080${path}`;
    }
    case "code":
      return block.text.replaceAll(SERVER, "http://10.20.0.5:8080");
  }
}

describe("the reference of the API", () => {
  it("has everything on the page that is in the file, in its order", () => {
    const shown = chapters.map(({ name, tiles }) =>
      [name, ...tiles.flatMap(({ title, blocks }) => [title ?? "", ...blocks.map(spelled)])].join(),
    );
    const file = text
      .slice(text.indexOf("\n## "))
      .replace(/^```\w+$/gm, "")
      .replaceAll("[!WARNING]", "")
      .replace(/\]\([^)]+\)/g, "");
    expect(letters(shown.join())).toBe(letters(file));
  });

  it("leaves no marks in what is read", () => {
    const words = blocks.flatMap((block) => {
      if (block.kind === "text" || block.kind === "warning") return block.words;
      if (block.kind === "list") return block.items.flat();
      if (block.kind === "requests") return block.all.flatMap(({ says }) => says);
      return block.kind === "table" ? block.rows.flat(2) : [];
    });
    expect(words.length).toBeGreaterThan(300);
    expect(words.filter(({ kind, text }) => kind === "plain" && /[`*[\]]/.test(text))).toEqual([]);
  });

  it("knows what can be asked, and who may", () => {
    const all = blocks.flatMap((block) => (block.kind === "requests" ? block.all : []));
    expect(all).toHaveLength([...text.matchAll(/^\| `[A-Z]+ \//gm)].length);
    expect(all).toContainEqual({ method: "POST", path: "/machines", role: "operator", says: wordsOf("Add one") });
  });

  it("puts the address of the server into what is not made of a request", () => {
    const code = blocks.flatMap((block) => (block.kind === "code" ? [block.text] : [])).join("\n");
    expect(code).toContain(`${SERVER}/api/v1/media/1/image`);
    expect(code).not.toContain("10.20.0.5:8080");
  });

  it("finds whatever it links to", () => {
    const links = text.match(/\]\(#[^)]+\)/g)!.map((link) => link.slice(3, -1));
    const ids = chapters.flatMap(({ id, tiles }) => [id, ...tiles.map((tile) => tile.id)]);
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) expect(ids).toContain(link);
  });

  it("reads the marks of a sentence", () => {
    expect(wordsOf("**Stop.** Ask `GET /x`, or [`apply`](../README.md#a-file) it")).toEqual([
      { kind: "strong", text: "Stop." },
      { kind: "plain", text: " Ask " },
      { kind: "code", text: "GET /x" },
      { kind: "plain", text: ", or " },
      { kind: "link", text: "apply", to: "https://github.com/gonetboot/netboot#a-file" },
      { kind: "plain", text: " it" },
    ]);
  });

  it("begins with the first chapter", () => {
    expect(chaptersOf("# A title\n\nWhat stands before.\n\n## One\n\nIn it.\n", SERVER)).toEqual([
      { id: "one", name: "One", tiles: [{ blocks: [{ kind: "text", words: wordsOf("In it.") }] }] },
    ]);
  });
});
