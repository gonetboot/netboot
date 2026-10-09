// SPDX-License-Identifier: Apache-2.0

import { formatName, FORMATS, type SnippetFormat } from "@/content/formats";
import type { Includer, Kind, Snippet, Template } from "@/features/templates/api";
import { slug } from "@/utils/slug";
import { count, listed, some } from "@/utils/words";

type Users = Pick<Template, "boot_entries" | "groups" | "machines">;

// uses says what has an installer read a file: Debian 13 uses it.
export function uses({ boot_entries, groups, machines }: Users): string {
  const names = [...boot_entries, ...groups, ...machines].map(({ name }) => name);
  if (!names.length) return "Nothing uses it yet";
  return `${some(names)} ${names.length === 1 ? "uses" : "use"} it`;
}

// usedBy is the same one by one, as what includes a snippet is told of.
export const usedBy = ({ boot_entries, groups, machines }: Users): Includer[] => [
  ...boot_entries.map(({ id, name, icon }) => ({
    kind: "boot_entry" as const,
    id,
    name,
    format: "" as const,
    system: icon,
  })),
  ...groups.map(({ id, name }) => ({ kind: "group" as const, id, name, format: "" as const, system: "" })),
  ...machines.map(({ id, name }) => ({ kind: "machine" as const, id, name, format: "" as const, system: "" })),
];

// What includes a snippet, in the order in which it is told of.
const INCLUDERS: [Includer["kind"], one: string, several?: string][] = [
  ["template", "template"],
  ["snippet", "snippet"],
  ["boot_entry", "boot entry", "boot entries"],
  ["group", "group"],
  ["machine", "machine"],
];

// whoIncludes counts what includes a snippet: 5 templates and 1 snippet.
export function whoIncludes(by: Includer[]): string {
  const counts = INCLUDERS.map(([kind, one, several]) => {
    const n = by.filter((includer) => includer.kind === kind).length;
    return n ? count(n, one, several) : "";
  });
  return listed(counts.filter(Boolean));
}

// included is the same as a sentence has it.
export function included({ for_windows, included_by }: Snippet): string {
  if (for_windows) return "Windows PE runs it once it has started";
  if (!included_by.length) return "Nothing includes it yet";
  return `${whoIncludes(included_by)} ${included_by.length === 1 ? "includes" : "include"} it`;
}

// lineOf is what a file has in it to include a snippet.
export const lineOf = (snippet: string): string => `{% include "${snippet}" %}`;

// includesIn is which snippets a text includes, by their slugs as the server finds them, and the first line of each.
export function includesIn(text: string): Map<string, number> {
  const found = new Map<string, number>();
  text.split("\n").forEach((line, i) => {
    for (const [, name] of line.matchAll(/\{%[-+]?\s*include\s+["']([^"']+)["']/g)) {
      if (!found.has(slug(name!))) found.set(slug(name!), i + 1);
    }
  });
  return found;
}

// paintedAs is the format whose colours a file has. What Windows runs is a script, and no XML like what it reads.
export const paintedAs = (kind: Kind, format: SnippetFormat, body: string): SnippetFormat =>
  kind === "snippet" && format === "unattend" && !/^\s*</.test(body) ? "any" : format;

// formatsOf is what somebody can choose from to write a file in.
export function formatsOf(kind: Kind): { value: SnippetFormat; name: string }[] {
  const all = Object.keys(FORMATS) as SnippetFormat[];
  return (kind === "snippet" ? ["any" as const, ...all] : all).map((value) => ({ value, name: formatName(value) }));
}
