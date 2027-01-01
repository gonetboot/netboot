// SPDX-License-Identifier: Apache-2.0

import type { Named } from "@/api/types";
import { formatName, FORMATS, type SnippetFormat } from "@/content/formats";
import type { Includer, Kind, Said, Snippet, Template } from "@/features/templates/api";
import { slug } from "@/utils/slug";
import { count, listed, some } from "@/utils/words";

type Users = Pick<Template, "boot_entries" | "groups" | "machines">;

// uses says what has an installer read a file: Debian 13 uses it.
export function uses({ boot_entries, groups, machines }: Users): string {
  const names = [...boot_entries, ...groups, ...machines].map(({ name }) => name);
  if (!names.length) return "Nothing uses it yet";
  return `${some(names)} ${names.length === 1 ? "uses" : "use"} it`;
}

// usesFor says with it which machines that is for: Debian 13 uses it, for web01 and web02.
export function usesFor(template: Users & { written_for: Named[] }): string {
  const whom = template.written_for.map(({ name }) => name);
  const others = whom.filter((name) => !template.machines.some((machine) => machine.name === name));
  return others.length ? `${uses(template)}, for ${some(others)}` : uses(template);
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

// lineOf is what a file has in it to include a snippet, and includedBy the snippet that a line is nothing but that of.
export const lineOf = (snippet: string): string => `{% include "${snippet}" %}`;
export const includedBy = (line: string): string =>
  /^\s*\{%[-+]?\s*include\s+["']([^"']+)["']\s*[-+]?%\}\s*$/.exec(line)?.[1] ?? "";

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

// whereOf says when something in a file holds for a machine: Only with `windows_admin_password`.
export function whereOf({ word, says }: NonNullable<Said["within"]>): string {
  if (word === "for") return `For each \`${says}\``;
  const only = word === "elif" ? "Otherwise" : "Only";
  const turned = word === "else";
  const [, not, name] = /^(not\s+)?([a-z][\w.]*)$/.exec(says) ?? [];
  if (name) return `${only} ${!not === turned ? "without" : "with"} \`${name}\``;
  const [, what, how, , words] = /^([a-z][\w.]*)\s*([=!])=\s*(["'])(.*)\3$/.exec(says) ?? [];
  if (what) return `${only} where \`${what}\` is ${(how === "!") === turned ? "" : "not "}“${words}”`;
  return turned ? `Where this does not hold: \`${says}\`` : `${only} where \`${says}\``;
}

// paintedAs is the format whose colours a file has. What Windows runs is a script, and no XML like what it reads.
export const paintedAs = (kind: Kind, format: SnippetFormat, body: string): SnippetFormat =>
  kind === "snippet" && format === "unattend" && !/^\s*</.test(body) ? "any" : format;

// formatsOf is what somebody can choose from to write a file in.
export function formatsOf(kind: Kind): { value: SnippetFormat; name: string }[] {
  const all = Object.keys(FORMATS) as SnippetFormat[];
  return (kind === "snippet" ? ["any" as const, ...all] : all).map((value) => ({ value, name: formatName(value) }));
}
