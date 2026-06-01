// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { STATUS } from "@/__tests__/server";
import { comingOf, failedOf, loadersOf, systemOf } from "@/features/media/__tests__/systems";
import type { Overview } from "@/features/overview/api";
import { steps, type Known } from "@/features/overview/first";

const NEW: Overview = {
  ...{ machines: 0, installing: { count: 0, machines: [] }, needing: { count: 0, machines: [] }, groups: [] },
  ...{ alone: { count: 0, machines: [] }, last_installed: null, strangers: { count: 0, items: [] } },
  ...{ begun: false, can_boot: false },
};
// far is how far one of the steps has come, which are the bootloaders, a system, a machine, and that they boot from here.
function far(which: number, known: Partial<Known>): [string, string] {
  const { state, far } = steps({ overview: NEW, systems: [], status: null, ...known })[which]!;
  return [state, far];
}

describe("the steps of the first day", () => {
  it("are open until something is known of them", () => {
    expect([0, 1, 2, 3].map((which) => far(which, {}))).toEqual(Array.from({ length: 4 }, () => ["open", ""]));
  });

  it("begin with the bootloaders, but for those that only start Windows", () => {
    expect(far(0, { status: STATUS })).toEqual(["done", "They are here."]);
    expect(far(0, { status: { ...STATUS, bootloaders: { all: 5, missing: 1 } } })).toEqual(["open", ""]);
    expect(far(0, { loaders: loadersOf(["wimboot"]) })).toEqual(["done", "They are here."]);
    const lacking = (last?: Parameters<typeof loadersOf>[1]) => ({ loaders: loadersOf(["snponly.efi"], last) });
    expect(far(0, lacking(comingOf(9, "iPXE")))).toEqual(["coming", "They are on their way."]);
    expect(far(0, lacking(failedOf(9, "iPXE", { reason: "boot.ipxe.org does not answer." })))).toEqual([
      "open",
      "Getting them did not work: boot.ipxe.org does not answer.",
    ]);
  });

  it("go on with a system, once a machine could boot it", () => {
    const [debian, rocky] = [systemOf(1, "Debian 13"), systemOf(2, "Rocky Linux 9")];
    const ready = { ...NEW, can_boot: true };
    expect(far(1, { overview: ready })).toEqual(["done", ""]);
    expect(far(1, { overview: ready, systems: [debian] })).toEqual(["done", "Debian 13 is here."]);
    expect(far(1, { overview: ready, systems: [debian, rocky] })).toEqual([
      "done",
      "Debian 13 and Rocky Linux 9 are here.",
    ]);
    const coming = [comingOf(3, "Debian 12"), comingOf(4, "Fedora 45")];
    expect(far(1, { systems: coming.slice(0, 1) })).toEqual(["coming", "Debian 12 is on its way."]);
    expect(far(1, { systems: coming })).toEqual(["coming", "Debian 12 and Fedora 45 are on their way."]);
    expect(far(1, { systems: [failedOf(5, "Debian 11")] })).toEqual(["open", "Debian 11 did not get here."]);
  });

  it("have a machine, and it boots from here", () => {
    expect(far(2, { overview: { ...NEW, machines: 1 } })).toEqual(["done", "1 machine is here."]);
    expect(far(2, { overview: { ...NEW, machines: 12 } })).toEqual(["done", "12 machines are here."]);
    const answers = { ...STATUS, dhcp: { ...STATUS.dhcp, status: "listening" as const } };
    expect(far(3, { status: answers })).toEqual(["done", "Netboot does."]);
    expect(far(3, { status: STATUS })).toEqual(["open", ""]);
    const asked = { ...NEW, strangers: { count: 1, items: [] } };
    expect(far(3, { overview: asked }), "because another server told it to").toEqual([
      "done",
      "The first one has asked.",
    ]);
  });
});
