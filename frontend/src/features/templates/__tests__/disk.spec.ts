// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { field, KICKSTART, reading } from "@/features/templates/__tests__/files";
import type { FormatInFull, Values } from "@/features/templates/api";
import { cutOf } from "@/features/templates/disk";
import { viewOf, type Row } from "@/features/templates/settings";

// said is the rows of a file that has some settings of the disk, with what they say.
const said = (settings: [id: string, values: Values | null][], format: FormatInFull = KICKSTART): Row[] =>
  viewOf(format, "", {
    ...reading()({ body: "" }),
    settings: settings.map(([id, values], i) => ({ id, values, within: null, lines: [{ from: i + 1, to: i + 1 }] })),
  }).rows;
const pieces = (rows: Row[]): string[] | undefined => cutOf(rows)?.map(({ name, says }) => `${name}: ${says}`);

describe("the picture of the disk", () => {
  it("has what the file makes of it", () => {
    expect(
      pieces(said([["autopart", { separate_boot: "true", boot_size: "1024", swap: "2560", filesystem: "xfs" }]])),
    ).toEqual(["Start: for the firmware", "/boot: 1 GB", "Swap: 2.5 GB", "/: all the rest, xfs"]);
    expect(pieces(said([["autopart", { separate_boot: "false", swap: "none" }]]))).toEqual([
      "Start: for the firmware",
      "/: all the rest",
    ]);
  });

  it("goes by what other settings say about it too, and leaves out what each machine has its own of", () => {
    expect(
      pieces(
        said([
          ["filesystem", { filesystem: '{{ filesystem | default("xfs") }}' }],
          ["autopart", { separate_boot: "true", swap: "512" }],
        ]),
      ),
    ).toEqual(["Start: for the firmware", "/boot: 1 GB", "Swap: 512 MB", "/: all the rest"]);
    expect(pieces(said([["autopart", { separate_boot: "true", boot_size: "{{ size }}" }]]))).toContain("/boot: ");
  });

  it("has a /boot wherever there are volumes, because GRUB finds no kernel in one", () => {
    const [disk, ...others] = KICKSTART.sections.filter(({ id }) => id === "partitioning");
    const method = { ...disk!.directives[0]!, id: "method", instead_of: "", fields: [field("method", "How")] };
    const format = { ...KICKSTART, sections: [{ ...disk!, directives: [...disk!.directives, method] }, ...others] };
    const has = (how: string): string[] =>
      pieces(
        said(
          [
            ["method", { method: how }],
            ["autopart", { separate_boot: "false" }],
          ],
          format,
        ),
      )!;
    expect([has("lvm").length, has("regular").length]).toEqual([3, 2]);
  });

  it("is not there where nothing says how it is cut, or nobody can tell", () => {
    expect(cutOf(said([["filesystem", { filesystem: "xfs" }]]))).toBeUndefined();
    expect(cutOf(said([["autopart", null]]))).toBeUndefined();
  });
});
