// SPDX-License-Identifier: Apache-2.0

import type { SnippetFormat } from "@/content/formats";
import type { FilledIn, Reading } from "@/features/templates/api";
import { isIn } from "@/features/templates/settings";
import { paint, type Kind } from "@/utils/paint";

// A file as a machine is sent it, in the parts that it has, with what was filled in told apart from what stands in the
// file. Headings, notes and empty lines are left out.
export interface SentPiece {
  words: string;
  kind: Kind;
  by?: FilledIn; // what it was made of
  goesOn: boolean; // it began in a line before
}
export interface SentRun {
  line: number; // of the first
  lines: SentPiece[][];
  snippet: string; // that all of it is from
  letters: number; // of a line that is too long to be read among others, and 0 otherwise
}
const LONG = 420; // letters
export interface SentPart {
  key: string;
  title: string;
  section: string;
  runs: SentRun[]; // lines that stay together
}

function piecesOf(text: string, filled: FilledIn[], format: SnippetFormat): SentPiece[][] {
  let at = 0;
  let next = 0;
  return paint(text, format).map((pieces) => {
    const line: SentPiece[] = [];
    for (const { kind, words } of pieces) {
      for (let from = 0; from < words.length;) {
        while (next < filled.length && filled[next]!.to <= at) next++;
        const by = filled[next];
        const isIt = !!by && by.from <= at;
        const until = !by ? Infinity : isIt ? by.to : by.from;
        const to = Math.min(words.length, from + until - at);
        line.push({
          kind,
          words: words.slice(from, to),
          by: isIt ? by : undefined,
          goesOn: isIt && line.length === 0 && by.from < at,
        });
        at += to - from;
        from = to;
      }
    }
    at++; // the line end
    return line;
  });
}

export function sentParts(
  text: string,
  filled: FilledIn[],
  format: SnippetFormat,
  { parts, notes }: Pick<Reading, "parts" | "notes">,
): SentPart[] {
  const lines = piecesOf(text, filled, format);
  const titles = new Map<string, number>();
  const all = parts.length ? parts : [{ title: "The file", from: 1, to: lines.length, heading: 0, section: "" }];
  return all
    .map(({ title, section, from, to, heading }) => {
      const n = (titles.get(title) ?? 0) + 1;
      titles.set(title, n);
      const runs: SentRun[] = [];
      for (let line = from + heading; line <= to; line++) {
        const pieces = lines[line - 1]!;
        if (!pieces.some(({ words }) => words.trim()) || notes.some((note) => isIn(note, line))) continue;
        const snippet = pieces.every(({ by }) => by?.snippet) ? pieces[0]!.by!.snippet : "";
        const long = pieces.reduce((n, { words }) => n + words.length, 0);
        const letters = long > LONG ? long : 0;
        const last = runs.at(-1);
        if (last && !letters && !last.letters && last.snippet === snippet) last.lines.push(pieces);
        else runs.push({ line, snippet, letters, lines: [pieces] });
      }
      return { key: `${title} ${n}`, title, section, runs };
    })
    .filter(({ runs }) => runs.length);
}
