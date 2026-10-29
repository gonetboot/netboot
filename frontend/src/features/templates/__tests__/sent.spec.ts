// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import type { FilledIn, Lines, PartOfText } from "@/features/templates/api";
import { sentParts, type SentPiece } from "@/features/templates/sent";

const filled = (text: string, words: string, more: Partial<FilledIn> = {}): FilledIn => {
  const from = text.indexOf(words);
  return { from, to: from + words.length, line: 1, names: ["x"], snippet: "", ...more };
};
const part = (title: string, from: number, to: number, heading = 0): PartOfText => ({
  title,
  from,
  to,
  heading,
  section: "clock",
  offers: [],
});
const read = (parts: PartOfText[] = [], notes: Lines[] = []): { parts: PartOfText[]; notes: Lines[] } => ({
  parts,
  notes,
});
// marked is a line with what was filled in in brackets, and a dot where that began in a line before.
const marked = (line: SentPiece[]): string =>
  line
    .map(({ words, by, goesOn }) => (by ? `${goesOn ? "." : ""}[${words}]` : words))
    .join("")
    .replaceAll("][", "");

describe("a file as a machine is sent it", () => {
  it("is one part where nobody knows any", () => {
    const text = "one\n\n \ntwo\n";
    const [all, ...others] = sentParts(text, [], "other", read());
    expect([all!.title, all!.key, all!.runs.map(({ line, lines }) => [line, lines.map(marked)]), others]).toEqual([
      "The file",
      "The file 1",
      [[1, ["one", "two"]]],
      [],
    ]);
  });

  it("has neither notes nor headings in it, nor a part of which nothing is left", () => {
    const text = "# Clock\nzone\n# why\nntp\n# Clock\n# nothing\n# Clock\nutc\n";
    const parts = [part("Clock", 1, 4, 1), part("Clock", 5, 6, 1), part("Clock", 7, 9, 1)];
    const notes = [
      { from: 3, to: 3 },
      { from: 6, to: 6 },
    ];
    expect(
      sentParts(text, [], "kickstart", read(parts, notes)).map(({ key, runs }) => [key, runs[0]!.lines.map(marked)]),
    ).toEqual([
      ["Clock 1", ["zone", "ntp"]],
      ["Clock 3", ["utc"]],
    ]);
  });

  it("has what was filled in told apart, letter by letter", () => {
    const text = 'zone "Asia/Tokyo" at Netboot, web01.example.com\n';
    const all = [filled(text, "Asia/Tokyo"), filled(text, "web01"), filled(text, "example.com")];
    const [only] = sentParts(text, all, "kickstart", read());
    expect(only!.runs[0]!.lines.map(marked)).toEqual(['zone "[Asia/Tokyo]" at Netboot, [web01].[example.com]']);
    expect(only!.runs[0]!.lines[0]!.filter(({ by }) => by === all[1]).map(({ words }) => words)).toEqual(["web01"]);
  });

  it("says where one goes on in the next line", () => {
    const text = "keys:\n  - a\n  - b\nend\n";
    const [only] = sentParts(text, [filled(text, "- a\n  - b")], "other", read());
    expect(only!.runs[0]!.lines.map(marked)).toEqual(["keys:", "  [- a]", ".[  - b]", "end"]);
  });

  it("keeps together what is of one snippet, and what is too long by itself", () => {
    const long = `d-i ${"x".repeat(500)}`;
    const text = `one\nmkdir a\nmkdir b\ntidy up\ntwo\n${long}\nthree\n`;
    const all = [
      filled(text, "mkdir a\nmkdir b\n", { names: [], snippet: "keys" }),
      filled(text, "tidy up\n", { names: [], snippet: "tidy" }),
    ];
    const [only] = sentParts(text, all, "other", read());
    expect(only!.runs.map(({ line, snippet, letters, lines }) => [line, snippet, letters, lines.length])).toEqual([
      [1, "", 0, 1],
      [2, "keys", 0, 2],
      [4, "tidy", 0, 1],
      [5, "", 0, 1],
      [6, "", 504, 1],
      [7, "", 0, 1],
    ]);
  });
});
