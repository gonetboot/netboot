// SPDX-License-Identifier: Apache-2.0

import { inWords } from "@/utils/words";

// The ways that a MAC is written: with colons or hyphens, with dots, or with nothing between.
const PAIR = "[0-9a-f]{2}";
const SHAPES = [
  new RegExp(`^${PAIR}([:-])(${PAIR}\\1){4}${PAIR}$`),
  /^[0-9a-f]{4}\.[0-9a-f]{4}\.[0-9a-f]{4}$/,
  /^[0-9a-f]{12}$/,
];

// macOf is a MAC as the server keeps it, however somebody wrote it, and nothing where it is none.
export function macOf(written: string): string {
  const text = written.trim().toLowerCase();
  if (!SHAPES.some((shape) => shape.test(text))) return "";
  return text
    .replace(/[^0-9a-f]/g, "")
    .match(/../g)!
    .join(":");
}

// wrongMAC is what is wrong with one, in the words that the server has for it.
export function wrongMAC(written: string): string {
  if (!written.trim() || macOf(written)) return "";
  const parts = written.split(/[:-]/).filter((part) => part.trim()).length;
  if (parts > 1 && parts < 9 && parts !== 6) return `A MAC has six parts, and this has ${inWords(parts)}.`;
  return "A MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b.";
}
