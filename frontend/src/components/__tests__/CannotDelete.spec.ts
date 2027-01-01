// SPDX-License-Identifier: Apache-2.0

import { mount, RouterLinkStub, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import type { Machine, Named } from "@/api/types";
import CannotDelete from "@/components/CannotDelete.vue";

const open = (machines: Machine[], groups?: Named[], foot = ""): VueWrapper =>
  mount(CannotDelete, {
    props: { title: "Debian 13 can’t be deleted yet", lead: "Give them something else first.", machines, groups },
    slots: foot ? { foot } : {},
    global: { stubs: { RouterLink: RouterLinkStub } },
  });
const web = (n: number, group_id: number | null = null): Machine[] =>
  Array.from({ length: n }, (_, i) => machineOf(`web${i + 1}`, "installed", { id: i + 1, group_id }));
const groups = (n: number): Named[] => Array.from({ length: n }, (_, i) => ({ id: i + 1, name: `Group ${i + 1}` }));
const names = (window: VueWrapper): string[] => window.findAll(".nb-app").map((one) => one.text());

describe("the window that says why something can’t be deleted yet", () => {
  it.each([
    [web(3), undefined, ["web1", "web2", "web3"]],
    [web(1), groups(1), ["Group 1The group", "web1"]],
    [web(8), undefined, web(8).map(({ name }) => name)],
    [web(1200), undefined, [...web(7).map(({ name }) => name), "+1,193and more"]],
    [
      web(17),
      groups(2),
      ["Group 1The group", "Group 2The group", "web1", "web2", "web3", "web4", "web5", "+12and more"],
    ],
    [web(5), groups(20), [...groups(7).map(({ name }) => `${name}The group`), "+18and more"]],
  ])("shows eight at most of who needs it (%#)", (machines, through, want) => {
    expect(names(open(machines, through))).toEqual(want);
  });

  it.each([
    [4, false],
    [5, true],
    [6, true],
    [7, false],
  ])("has five or six of them in one row (%i)", (n, inOne) => {
    expect(open(web(n)).find(".nb-apps-six").exists()).toBe(inOne);
  });

  it("leads to each of them, and has in a group those of its own", () => {
    const window = open([...web(2, 2), machineOf("db1", "installed", { id: 9 })], groups(2));
    expect(window.findAllComponents(RouterLinkStub).map((link) => link.props("to"))).toEqual([
      ...["group-1", "group-2"].map((name) => ({ name: "group", params: { name } })),
      ...["web1", "web2", "db1"].map((name) => ({ name: "machine", params: { name } })),
    ]);
    expect(window.findAll(".nb-folder").map((folder) => folder.findAll(".nb-ico").length)).toEqual([0, 2]);
  });

  it("is closed, unless there is something better to do", async () => {
    const window = open(web(1));
    expect(window.get("footer").text()).toBe("Close");
    expect(window.get("footer .btn-primary").text()).toBe("Close");
    await window.get("footer .btn").trigger("click");
    await window.get(".nb-close").trigger("click");
    expect(window.emitted("close")).toHaveLength(2);

    const helps = open(web(1), [], "<button class='btn btn-primary'>Move them…</button>");
    expect(helps.findAll("footer .btn").map((one) => one.text())).toEqual(["Close", "Move them…"]);
    expect(helps.get("footer .btn-primary").text()).toBe("Move them…");
  });
});
