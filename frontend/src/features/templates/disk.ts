// SPDX-License-Identifier: Apache-2.0

import type { Values } from "@/features/templates/api";
import type { Row } from "@/features/templates/settings";

// What a file cuts the disk into, for a picture of it.
export interface Piece {
  kind: "start" | "boot" | "swap" | "root";
  name: string;
  says: string;
  wide: number;
}

const size = (mb: string): string => {
  const n = Number(mb);
  if (!Number.isFinite(n)) return "";
  return n >= 1024 ? `${Math.round((n / 1024) * 10) / 10} GB` : `${n} MB`;
};

// cutOf is nothing where the file says it in another way than by the sizes of what there is.
export function cutOf(rows: Row[]): Piece[] | undefined {
  const cut = rows.find(({ way, said }) => said.values && way.fields.some(({ name }) => name === "separate_boot"))?.said
    .values;
  if (!cut) return undefined;
  const all = rows.reduce<Values>((some, { said }) => ({ ...some, ...said.values }), {});
  const system = cut.filesystem ?? "";
  return [
    { kind: "start", name: "Start", says: "for the firmware", wide: 1.3 },
    // GRUB has to find its kernel outside of LVM, so there is always one with that.
    ...(cut.separate_boot === "true" || (all.method ?? "regular") !== "regular"
      ? [{ kind: "boot" as const, name: "/boot", says: size(cut.boot_size ?? "1024"), wide: 1.2 }]
      : []),
    ...(cut.swap && cut.swap !== "none"
      ? [{ kind: "swap" as const, name: "Swap", says: size(cut.swap), wide: 1.2 }]
      : []),
    { kind: "root", name: "/", says: /^\w+$/.test(system) ? `all the rest, ${system}` : "all the rest", wide: 6 },
  ];
}
