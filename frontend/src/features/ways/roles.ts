// SPDX-License-Identifier: Apache-2.0

import type { Role } from "@/content/roles";
import { mergeEntries, type Entry, type Merge } from "@/utils/merge";

// Which group gets which role is a text to the server: one to a line, with the name of the group, = and the role. A name in
// a directory has equals signs of its own.

export const readRoles = (text: string): Entry<Role>[] =>
  text
    .split("\n")
    .filter(Boolean)
    .map((line) => [line.slice(0, line.lastIndexOf("=")), line.slice(line.lastIndexOf("=") + 1) as Role]);

export const writeRoles = (roles: Entry<Role>[]): string => roles.map(([group, role]) => `${group}=${role}`).join("\n");

// mergeRoles goes group by group.
export const mergeRoles: Merge<string> = (was, written, now) =>
  writeRoles(mergeEntries(readRoles(was), readRoles(written), readRoles(now)));
