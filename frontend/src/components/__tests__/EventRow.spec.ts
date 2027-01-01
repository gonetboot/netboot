// SPDX-License-Identifier: Apache-2.0

import { mount, RouterLinkStub, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import type { MachineEvent } from "@/api/types";
import EventRow from "@/components/EventRow.vue";
import type { EventKind } from "@/content/events";
import { clock } from "@/utils/time";

const NOW = new Date(2000, 11, 23, 14, 32);
const WEB03 = machineOf("web03", "installing", { id: 3, percent: 57 });

const happened = (kind: EventKind, more: Partial<MachineEvent> = {}): MachineEvent => ({
  id: 1,
  at: NOW.toISOString(),
  kind,
  machine: WEB03,
  mac: "",
  address: "",
  system: "",
  person: "",
  detail: "",
  seconds: 0,
  ...more,
});
const row = (event: MachineEvent): VueWrapper =>
  mount(EventRow, { props: { event, now: NOW }, global: { stubs: { RouterLink: RouterLinkStub } } });
const words = (kind: EventKind, what: Partial<MachineEvent> = {}): string =>
  row(happened(kind, what)).get(".nb-row-words").text().replace("web03", "").trim();

describe("what happened to a machine", () => {
  it("is said for everything that can happen", () => {
    const debian = { system: "Debian 13" };
    expect([
      words("added", { person: "alice" }),
      words("to_install", { ...debian, person: "alice" }),
      words("to_start", { system: "Memtest86+ 7", person: "ben" }),
      words("booted", debian),
      words("started", debian),
      words("finished", { ...debian, seconds: 7 * 60 + 12, detail: "/dev/nvme0n1" }),
      words("stopped", { ...debian, detail: "It found no disk to install on." }),
      words("own_disk"),
      words("stranger", { machine: null }),
      words("stranger"),
    ]).toEqual([
      "Was added by alice",
      "Was asked to install by alice",
      "Was asked to start Memtest86+ 7 by ben",
      "Fetched its boot script",
      "Began installing Debian 13",
      "Finished installing Debian 13, in 7 minutes",
      "Stopped, it found no disk to install on",
      "Was sent to its own disk",
      "Asked to boot, and nobody has added it",
      "Asked to boot, before it was added",
    ]);
  });

  it("says how long an install took, or who said that it was over", () => {
    const finished = (what: Partial<MachineEvent>): string => words("finished", { system: "Debian 13", ...what });
    expect([{ seconds: 12 }, { seconds: 61 }, { seconds: 90 }, { person: "ben" }].map(finished)).toEqual([
      "Finished installing Debian 13, in less than a minute",
      "Finished installing Debian 13, in 1 minute",
      "Finished installing Debian 13, in 2 minutes",
      "Finished installing Debian 13, according to ben",
    ]);
  });

  it("says why, where that is known", () => {
    expect([
      words("stopped"),
      words("stopped", { detail: "This machine has 3 disks. Say which on its page." }),
      words("own_disk", { detail: "It has nothing to boot." }),
      words("own_disk", { detail: "Network boot is off for Web servers." }),
      words("own_disk", { person: "alice" }),
      words("added"),
    ]).toEqual([
      "Stopped",
      "Stopped: This machine has 3 disks. Say which on its page",
      "Was sent to its own disk, it had nothing to boot",
      "Was sent to its own disk: Network boot is off for Web servers",
      "Was sent to its own disk by alice",
      "Was added",
    ]);
  });

  it("leads to the machine, as it is doing now, and has the time of today or the day", () => {
    const today = row(happened("started", { system: "Debian 13" }));
    expect(today.getComponent(RouterLinkStub).props("to")).toEqual({ name: "machine", params: { name: "web03" } });
    expect(today.find(".nb-ico-filling").exists()).toBe(true);
    expect(today.find(".bi-chevron-right").exists()).toBe(false);
    expect(today.get("time").text()).toBe(clock(NOW));
    expect(today.get("time").attributes("title")).toBe(`Today, ${clock(NOW)}`);

    const at = new Date(2000, 11, 18, 15, 41);
    const before = row(happened("started", { at: at.toISOString() }));
    expect(before.get("time").text()).toBe("Dec\u00a018");
    expect(before.get("time").attributes("title")).toBe(`Dec\u00a018, ${clock(at)}`);
  });

  it("leads nowhere for a machine that nobody has added, which has only its MAC", () => {
    const stranger = row(happened("stranger", { machine: null, mac: "9c:6b:00:1e:42:a7", address: "10.20.0.151" }));
    expect(stranger.get("b").text()).toBe("9c:6b:00:1e:42:a7");
    expect(stranger.find(".nb-ico-none").exists()).toBe(true);
    expect(stranger.findComponent(RouterLinkStub).exists()).toBe(false);
  });
});
