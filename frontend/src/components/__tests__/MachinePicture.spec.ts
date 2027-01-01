// SPDX-License-Identifier: Apache-2.0

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import FolderPicture from "@/components/FolderPicture.vue";
import MachineApp from "@/components/MachineApp.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import type { State } from "@/content/states";
import { CALLED, DRAWN, lookOf } from "@/content/systems";

describe("the picture of a machine", () => {
  it.each<[State, string, string]>([
    ["nothing", "nb-ico-none", ""],
    ["ready", "nb-ico-waiting", "nb-mark-primary"],
    ["cannot_boot", "nb-ico-waiting", "nb-mark-danger"],
    ["booting", "nb-ico-filling", ""],
    ["installing", "nb-ico-filling", ""],
    ["silent", "nb-ico-filling", "nb-mark-warning"],
    ["stopped", "nb-of-debian", "nb-mark-danger"],
    ["installed", "nb-of-debian", ""],
    ["own_disk", "nb-of-debian", ""],
  ])("shows that it is %s", (state, look, mark) => {
    const picture = mount(MachinePicture, { props: { machine: machineOf("web01", state, { percent: 57 }) } });
    expect(picture.classes()).toContain(look);
    const marks = picture.findAll(".nb-mark").map((one) => one.classes().at(-1));
    expect(marks).toEqual(mark ? [mark] : []);
    const filled = picture.findAll<HTMLElement>(".nb-ico-filled");
    expect(filled.map(({ element }) => element.style.getPropertyValue("--nb-percent"))).toEqual(
      look === "nb-ico-filling" ? ["57"] : [],
    );
  });

  it("has a word under it where one is needed", () => {
    const under = (state: State, minutes_left: number | null = null, more = {}): string => {
      const machine = machineOf("web01", state, { minutes_left });
      return mount(MachineApp, { props: { machine, button: true, ...more } }).text();
    };
    expect(under("installed")).toBe("web01");
    expect(under("installing", 3)).toBe("web013 min left");
    expect(under("installing")).toBe("web01Installing");
    expect(under("booting", 11)).toBe("web01Booting");
    expect(under("cannot_boot")).toBe("web01Can’t boot");
    expect(under("stopped", null, { bare: true })).toBe("web01");
  });

  it("is that of something else for a system that nobody has heard of", () => {
    expect(lookOf("temple")).toEqual({ name: "other", icon: "disc" });
    expect(DRAWN.every((system) => lookOf(system).name === system)).toBe(true);
    expect(Object.keys(CALLED).sort(), "each has a name to choose it by").toEqual([...DRAWN].sort());
    expect(mount(SheetPicture, { props: { system: "temple" } }).classes()).toContain("nb-of-other");
  });
});

describe("a folder", () => {
  it("has the first nine of what is in it", () => {
    const machines = Array.from({ length: 12 }, (_, id) => machineOf(`web${id}`, "installed", { id }));
    expect(mount(FolderPicture, { props: { machines } }).findAll(".nb-ico")).toHaveLength(9);
  });

  it("can be empty", () => {
    const folder = mount(FolderPicture, { props: { machines: [] } });
    expect(folder.classes()).toContain("nb-folder-empty");
    expect(folder.find(".bi-plus-lg").exists()).toBe(true);
  });
});
