// SPDX-License-Identifier: Apache-2.0

import { afterEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";

const open = (address: string, answers: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, { "GET /auth": signedIn(), ...answers });
const examples = ({ app }: Opened): string[] => app.findAll(".nb-docs .nb-code").map((code) => code.text());
const chapter = ({ app }: Opened): string => app.get(".nb-pills [aria-current]").text();

afterEach(() => localStorage.clear());

describe("the page about the API", () => {
  it("begins with how to begin, and has the address of this server in its examples", async () => {
    const page = await open("/settings/api");
    expect(chapter(page)).toBe("Beginning");
    expect(page.app.text()).toContain("Whoever has an account makes a token");
    expect(examples(page)[0]).toContain(`${location.origin}/api/v1/auth/me`);
    expect(page.app.html()).not.toContain("10.20.0.5:8080");
  });

  it("shows one chapter at a time, and the first one where the address has none that there is", async () => {
    const page = await open("/settings/api?about=nothing");
    expect(chapter(page)).toBe("Beginning");
    const pill = page.app.findAll(".nb-pills a").find((one) => one.text() === "Machines")!;
    await pill.trigger("click");
    await settled();
    expect(page.at()).toBe("/settings/api?about=machines");
    expect(chapter(page)).toBe("Machines");
    expect(page.app.text()).toContain("Have machines install what they boot, which wipes their disks");
    expect(page.app.text()).not.toContain("Whoever has an account makes a token");
  });

  it("leads from one chapter to a title in another", async () => {
    const page = await open("/settings/api?about=machines");
    const { app } = page;
    const links = app.findAll(".nb-docs a").map((one) => one.attributes("href"));
    expect(links).toContain("/settings/api?about=boot-entries#which-answer-file-a-machine-gets");
    await page.router.push("/settings/api?about=boot-entries#which-answer-file-a-machine-gets");
    await settled();
    expect(app.get("#which-answer-file-a-machine-gets").text()).toContain("Which answer file a machine gets");
  });

  it("writes every example for Ansible too, and remembers who wants that", async () => {
    const page = await open("/settings/api?about=machines");
    expect(examples(page).every((text) => text.includes("curl"))).toBe(true);
    await page.press("Ansible");
    expect(examples(page).length).toBeGreaterThan(0);
    expect(examples(page).every((text) => text.includes("ansible.builtin.uri"))).toBe(true);
    page.app.unmount();
    expect(examples(await open("/settings/api?about=groups"))[0]).toContain("ansible.builtin.uri");
  });

  it("works in a browser that remembers nothing", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("not in a private window");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("not in a private window");
    });
    const page = await open("/settings/api?about=groups");
    await page.press("Ansible");
    expect(examples(page)[0]).toContain("ansible.builtin.uri");
  });

  it("asks this server, and shows what it answers", async () => {
    const page = await open("/settings/api?about=machines", {
      "GET /machines": { items: [{ id: 7 }], groups: [] },
      "GET /machines/7/preview": { script: "#!ipxe" },
      "GET /machines/8/preview": refuse(404, "There is no such machine"),
    });
    await page.press("Try it /machines/:id/preview");
    expect(page.app.get(".nb-window").text()).toContain("GET /machines/7/preview");
    expect(page.app.get(".nb-window .nb-code").text()).toContain('"script": "#!ipxe"');
    await page.fill("What to ask for, after /api/v1", "/machines/8/preview");
    await page.press("Ask");
    expect(page.app.get("[role=alert]").text()).toBe("There is no such machine");
    await page.app.get(".nb-window [aria-label=Close]").trigger("click");
    expect(page.app.find(".nb-window").exists()).toBe(false);
  });

  it("asks for the first one there could be, where it knows of none", async () => {
    const page = await open("/settings/api?about=machines", { "GET /machines": { items: [], groups: [] } });
    await page.press("Try it /machines/:id");
    expect(page.server.asked).toHaveBeenLastCalledWith("GET /machines/1");
    page.app.unmount();
    const templates = await open("/settings/api?about=templates", { "GET /templates": refuse(500, "It broke") });
    await templates.press("Try it /templates/:id");
    expect(templates.server.asked).toHaveBeenLastCalledWith("GET /templates/1");
  });

  it("knows a name for what has one", async () => {
    const page = await open("/settings/api?about=templates", { "GET /formats/preseed": { id: "preseed" } });
    await page.press("Try it /formats/:format");
    expect(page.app.get(".nb-window .nb-code").text()).toContain('"id": "preseed"');
  });

  it("offers nobody to try what they may not", async () => {
    const page = await open("/settings/api?about=machines", { "GET /auth": signedIn({ role: "viewer" }) });
    const offers = page.app.findAll(".nb-docs button").map((one) => one.text());
    expect(offers).toContain("Try it /machines/:id");
    expect(offers).not.toContain("Try it /machines/:id/preview");
  });
});
