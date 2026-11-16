// SPDX-License-Identifier: Apache-2.0

import type { EntryInFull, EntryRequest } from "@/features/entries/api";
import type { Values } from "@/utils/values";

// EntryDraft is an entry as it is written in the fields of a form.
export interface EntryDraft extends Omit<Required<EntryRequest>, "initrds" | "template_id"> {
  initrds: string; // with a space between them
  template_id: number; // 0 for none
}

// What Windows PE does not start without, in the order that it is given them. They are there to be filled in from the
// beginning. The first is for a BIOS, which no Arm machine has.
const NEEDED = ["bootmgr", "bcd", "boot.sdi", "boot.wim"];
const withNeeded = (files: Values): Values => ({ ...Object.fromEntries(NEEDED.map((name) => [name, ""])), ...files });
export const missingOf = ({ files, arch }: EntryDraft): string[] =>
  NEEDED.filter((name) => !files[name]?.trim() && !(name === NEEDED[0] && arch === "aarch64"));

// Every script begins with this, and so does one that nobody has written yet.
const BEGINS = "#!ipxe\n";
export const isWritten = (script: string): boolean => !["", BEGINS.trim()].includes(script.trim());

export const newDraft = (): EntryDraft => ({
  name: "",
  slug: "",
  description: "",
  icon: "other",
  arch: "x86_64",
  method: "linux",
  kernel: "",
  initrds: "",
  shim: "",
  cmdline: "",
  files: withNeeded({}),
  wimboot_args: "",
  image: "",
  script: BEGINS,
  template_id: 0,
  variables: {},
});

export const draftOf = (entry: EntryInFull): EntryDraft => ({
  name: entry.name,
  slug: entry.slug,
  description: entry.description,
  icon: entry.icon,
  arch: entry.arch,
  method: entry.method,
  kernel: entry.kernel,
  initrds: entry.initrds.join(" "),
  shim: entry.shim,
  cmdline: entry.cmdline,
  files: withNeeded(entry.files),
  wimboot_args: entry.wimboot_args,
  image: entry.image,
  script: entry.script || BEGINS,
  template_id: entry.template?.id ?? 0,
  variables: entry.variables,
});

// requestOf is what the server is told of a draft, or of what was changed in one.
export function requestOf({ initrds, template_id, ...same }: Partial<EntryDraft>): EntryRequest {
  const request: EntryRequest = { ...same };
  if (initrds !== undefined) request.initrds = initrds.split(/\s+/).filter(Boolean);
  if (template_id !== undefined) request.template_id = template_id || null;
  return request;
}
