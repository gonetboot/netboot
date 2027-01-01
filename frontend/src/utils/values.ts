// SPDX-License-Identifier: Apache-2.0

import { mergeField, mergeWhole, type Merge } from "@/utils/merge";

// Names and what each is: the variables that answer files are given, and the files of Windows PE.
export type Values = Record<string, string>;

// withValue is the same with one of them set, and without it where there is nothing to say.
export function withValue(all: Values, name: string, value: string): Values {
  const others = Object.fromEntries(Object.entries(all).filter(([other]) => other !== name));
  return value ? { ...others, [name]: value } : others;
}

// diskNames is the variables that say which disk is installed onto. They have a field of their own (DiskField).
export const diskNames = (windows = false): string[] => [windows ? "windows_disk" : "disk", "disk_type"];

// WINDOWS_NAMES is the variables that only Windows is told. They have fields of their own too.
export const WINDOWS_NAMES = ["windows_image", "windows_product_key", "windows_admin_password"];

// DISKS is what disk_type can say: of which kind the only disk is that is meant.
export const DISKS: Record<string, string> = {
  nvme: "Its only NVMe disk",
  scsi: "Its only SCSI or SATA disk",
  virtio: "Its only VirtIO disk",
  xen: "Its only Xen disk",
  emmc: "Its only eMMC",
};

// mergeVariables puts together what two people made of the variables. Which disk is installed onto is one thing, though more
// than one of them can say it: half of it from each could name a disk that whoever saves it does not mean.
export const mergeVariables: Merge<Values> = (was, written, now) => ({
  ...mergeWhole(sayingDisk(was), sayingDisk(written), sayingDisk(now)),
  ...mergeField(sayingDisk(was, false), sayingDisk(written, false), sayingDisk(now, false)),
});
const sayingDisk = (all: Values, does = true): Values =>
  Object.fromEntries(
    Object.entries(all).filter(([name]) => [...diskNames(), ...diskNames(true)].includes(name) === does),
  );

// toRead is them for whoever only reads them, by name. Of those that are secret there is nothing but the name (hidden).
export const toRead = (all: Values, hidden: string[]): [string, string][] =>
  [...Object.entries(all), ...hidden.map((name): [string, string] => [name, "Not shown"])].sort(([a], [b]) =>
    a.localeCompare(b),
  );

// wrongWith is what is wrong with one of them, for one that has a field of its own. The server says it of the first that it
// finds something wrong with, in a sentence that begins with its name.
export const wrongWith = (name: string, said = ""): string =>
  said.startsWith(`${name} `) ? `This${said.slice(name.length)}` : "";
