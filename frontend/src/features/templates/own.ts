// SPDX-License-Identifier: Apache-2.0

import type { Own } from "@/features/templates/api";

// A value that each machine can have its own of, in a file: {{ timezone | default("UTC") }}. A form says it in two fields,
// who has it and what the others get.
export interface Answer {
  own: boolean;
  others: string; // or what all of them get, where none has its own
}

const QUOTED = String.raw`"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'`;
const bare = (text: string): string => text.replace(/\s+/g, "");
const read = (quoted: string): string => quoted.replace(/\\(.)/g, "$1");
const write = (words: string): string => words.replace(/["\\]/g, String.raw`\$&`);

// readOwn takes such a value apart. Somebody may have written it with other blanks and other quotes, and that is the same.
export function readOwn({ variable, before, after, alone }: Own, text: string): Answer {
  const others = (words: string): Answer => ({ own: true, others: words });
  if (alone && bare(text) === bare(before)) return others("");
  if (!alone && text.startsWith(before) && text.endsWith(after)) {
    const inside = text.slice(before.length, -after.length);
    if (/^(?:[^"\\]|\\.)*$/.test(inside)) return others(read(inside));
  }
  const name = variable.replace(".", String.raw`\.`);
  if (!alone && new RegExp(String.raw`^\{\{-?\s*${name}\s*\|\s*default\(`).test(before)) {
    const found = new RegExp(
      String.raw`^\{\{-?\s*${name}\s*(?:\|\s*default\(\s*(?:${QUOTED})\s*(?:,\s*true\s*)?\)\s*)?-?\}\}$`,
    ).exec(text.trim());
    if (found) return others(read(found[1] ?? found[2] ?? ""));
  }
  return { own: false, others: text };
}

export const writeOwn = ({ before, after, alone }: Own, { own, others }: Answer): string =>
  !own ? others : alone ? before : before + write(others) + after;

// otherwiseIn is what a file gives the machines that have none of something: the first that it says about that.
export function otherwiseIn(text: string, variable: string): string | undefined {
  const name = variable.replace(".", String.raw`\.`);
  const found = new RegExp(String.raw`\{\{[^}]*?\b${name}\b[^}]*?(?:\|\s*default\(\s*|\belse\s+)(?:${QUOTED})`).exec(
    text,
  );
  return found ? read(found[1] ?? found[2] ?? "") : undefined;
}
