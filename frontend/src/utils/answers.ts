// SPDX-License-Identifier: Apache-2.0

import type { AnswerFile, BootEntry, ItsFile, Named } from "@/api/types";
import { pictureOf, type Format } from "@/content/formats";

// Which file answers the installer of a machine: the one that is chosen nearest to it. The server decides that in the same
// way (services/answers), and this is for saying it before anything is saved.

type Entry = Pick<BootEntry, "id" | "name" | "reads" | "template">;

// What a group says for its machines.
interface Group {
  boot_entry: Named | null;
  template: AnswerFile | null;
}

// answersOf is the file that a machine gets for what it boots: its own, or that of its group, or what the entry comes with.
// Without one it only starts that. What a group has is meant for its own entry. For a machine that is set to something else
// it only counts where that reads the same format.
export function answersOf(
  entry: Entry | undefined,
  { own, group }: { own?: AnswerFile; group?: Group } = {},
): ItsFile | null {
  if (!entry || entry.reads === null) return null;
  const its = group?.template;
  const groups = its && (group.boot_entry?.id === entry.id || fits(its, entry.reads)) ? its : null;
  const file = own ?? groups ?? entry.template;
  if (!file) return null;
  const from = own ? "machine" : groups ? "group" : "boot_entry";
  return { ...file, from, wrong: whyNot(file, entry) };
}

// pictureFor is whose picture the file has beside what is booted. One that its installer cannot read is of somebody else.
export const pictureFor = ({ format, wrong }: Pick<ItsFile, "format" | "wrong">, icon = ""): string =>
  pictureOf(format, wrong ? "" : icon);

// Nobody knows it of every file: it can be in a format that has no name here, and so can what an installer reads.
const fits = ({ format }: AnswerFile, reads: Format | ""): boolean =>
  format === reads || format === "other" || reads === "";

function whyNot({ name, format }: AnswerFile, { name: entry, reads }: Entry): string {
  if (!reads || reads === "other" || format === "other" || format === reads) return "";
  return `${name} is ${KINDS[format]}, and ${entry} reads ${KINDS[reads]}.`;
}

// KINDS is what a file of each format is called in a sentence.
const KINDS: Record<Exclude<Format, "other">, string> = {
  preseed: "a preseed file",
  kickstart: "a Kickstart file",
  "cloud-init": "a cloud-init file",
  autoyast: "an AutoYaST file",
  unattend: "an unattend.xml",
  ignition: "an Ignition file",
};
