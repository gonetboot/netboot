// SPDX-License-Identifier: Apache-2.0

// slug is a name for where not every character will do: a path, a hostname, a file. Debian 13 is debian-13. The server
// works out the same (services/names), and has the last word.
export const slug = (name: string): string => joined(name, /[^a-z0-9._]+/g);

// pathOf is a name as the address of its page has it: Debian 13 is at /boot-entries/debian-13. Unlike a slug it can be of any
// alphabet. The server works out the same (Path), and no two of a kind can have one that is.
export const pathOf = (name: string): string => joined(name, /[^\p{L}\p{M}\p{N}._]+/gu) || "-";

const joined = (name: string, gaps: RegExp): string =>
  name
    .toLowerCase()
    .replace(gaps, "-")
    .replace(/^[-._]+|[-._]+$/g, "");
