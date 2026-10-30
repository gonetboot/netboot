// SPDX-License-Identifier: Apache-2.0

import type { Look } from "@/content/sections";
import type { Snippet } from "@/features/templates/api";
import type { Row, Setting, View } from "@/features/templates/settings";

// Looks for something in all that a file can say: by its plain name, by what is said about it, and by what the file has for
// it. Swap finds something, and so does time zone, or passwd/root.
export interface Hit {
  key: string;
  name: string;
  about: string;
  part: string; // that it is in the list with
  look: Look;
  line?: number; // where it is, if it is there
  setting?: Setting;
  row?: Row;
  snippet?: string;
  words: string; // all of what it is found by, besides its name
}

const first = (sentences: string): string => sentences.split(/(?<=\.)\s/)[0]!;

// hitsFor is all there is, part by part: each setting, and each time that the file has it.
export function hitsFor({ settings, rows, parts }: View, lines: string[], lookOf: (section: string) => Look): Hit[] {
  return settings.flatMap((setting): Hit[] => {
    const { id, name, section, ways } = setting;
    const part = parts.find(({ offers }) => offers.includes(section.id))?.title ?? section.label;
    const words = [
      id,
      section.label,
      part,
      ...ways.flatMap((way) => [way.label, way.description, ...way.fields.map(({ label }) => label)]),
    ];
    const hit = { name, about: first(ways[0]!.description), part, look: lookOf(section.id), setting };
    const there = rows.filter((row) => row.setting === setting);
    if (!there.length && !ways.some(({ offered }) => offered)) return [];
    if (!there.length) return [{ ...hit, key: id, words: words.join(" ") }];
    return there.map((row) => {
      const { from, to } = row.said.lines[0]!;
      const itself = lines.slice(from - 1, to).join(" ");
      return { ...hit, key: row.key, row, line: from, words: `${words.join(" ")} ${itself}` };
    });
  });
}

export const hitsIn = (
  snippets: Snippet[],
  part: string,
  look: Look,
  included: (snippet: Snippet) => number | undefined,
): Hit[] =>
  snippets.map((snippet) => ({
    key: `snippet ${snippet.name}`,
    name: snippet.name,
    about: first(snippet.comment),
    part,
    look: { ...look, icon: "puzzle-fill" },
    line: included(snippet),
    snippet: snippet.name,
    words: `${part} ${snippet.comment}`,
  }));

// find is those that somebody means, the best first. Without a word it is all of them, as they are.
export function find(hits: Hit[], words: string): Hit[] {
  const wanted = words.toLowerCase().split(/\s+/).filter(Boolean);
  if (!wanted.length) return hits;
  const scores = new Map<Hit, number>();
  for (const hit of hits) {
    const [name, also] = [hit.name.toLowerCase(), hit.words.toLowerCase()];
    const each = wanted.map((word) =>
      name.startsWith(word) ? 5 : name.includes(word) ? 4 : also.includes(word) ? 1 : 0,
    );
    if (each.every(Boolean))
      scores.set(
        hit,
        each.reduce<number>((sum, one) => sum + one, 0),
      );
  }
  return [...scores.keys()].sort((a, b) => scores.get(b)! - scores.get(a)!);
}
