// SPDX-License-Identifier: Apache-2.0

import type { Values } from "@/utils/values";

// OWN is the variables that have a field of their own on the page. All the others are in a list there.
export const OWN = [
  "root_authorized_keys",
  "root_password_crypted",
  "windows_admin_password",
  "timezone",
  "ntp_server",
  "locale",
  "keymap",
  "windows_timezone",
] as const;
export type Own = (typeof OWN)[number];

export type Defaults = Record<Own, string> & { others: Values };

const isOwn = (name: string): boolean => (OWN as readonly string[]).includes(name);

export function draftOf(all: Values): Defaults {
  const own = Object.fromEntries(OWN.map((name) => [name, all[name] ?? ""])) as Record<Own, string>;
  return { ...own, others: Object.fromEntries(Object.entries(all).filter(([name]) => !isOwn(name))) };
}

// requestOf is what is to be something else than it was. Somebody may have changed another one meanwhile, so nothing is
// said of those that were left alone.
export function requestOf({ others, ...own }: Partial<Defaults>, was: Defaults): Record<string, string | null> {
  const changes: Record<string, string | null> = {};
  for (const [name, value] of Object.entries(own)) changes[name] = value || null;
  if (!others) return changes;
  for (const name of Object.keys(was.others)) if (!Object.hasOwn(others, name)) changes[name] = null;
  for (const [name, value] of Object.entries(others)) if (was.others[name] !== value) changes[name] = value;
  return changes;
}

// wrongOthers is what the server found wrong with one that has no field of its own, or with all of them together.
export const wrongOthers = (fields: Readonly<Values>): string | undefined =>
  Object.entries(fields).find(([name]) => !isOwn(name))?.[1];
