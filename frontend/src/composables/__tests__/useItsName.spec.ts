// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { saves, signedIn } from "@/__tests__/server";
import { pageOf } from "@/utils/pages";

// A page that is read again every ten seconds, and has fields to write in.
const group = (id: number, name: string, more: object = {}): object => ({
  id,
  name,
  description: "",
  boot_entry: null,
  template: null,
  paused: false,
  machines: [],
  cmdline: "",
  variables: {},
  hidden_variables: [],
  created_at: "2000-11-30T20:12:00Z",
  updated_at: "2000-11-30T20:12:00Z",
  ...more,
});
const WEB = group(3, "Web servers");
const nothing = { items: [] };

const open = (address: string): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn(),
    "GET /boot-entries": nothing,
    "GET /templates": nothing,
    "GET /groups": { items: [WEB] },
    "GET /groups/3": WEB,
    "GET /groups/6": group(6, "Databases"),
    "GET /events?group_id=3&limit=5": nothing,
    "GET /events?group_id=6&limit=5": nothing,
  });
const title = ({ app }: Opened): string => app.get("h1").text();

// called has somebody else give the group another name, which the page sees a moment later.
async function called(page: Opened, name: string): Promise<void> {
  page.server.answers["GET /groups/3"] = group(3, name);
  vi.advanceTimersByTime(10_000);
  await settled();
}

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

describe("the address of something that gets another name", () => {
  it("has that at once, and the page stays as it is", async () => {
    const page = await open("/groups");
    await page.app.get('a[href="/groups/web-servers"]').trigger("click");
    await settled();
    const head = page.app.get("h1").element;
    await page.fill("Name", "Front ends");
    saves(page.server, "/groups/3", group(3, "Front ends"));
    await page.press("Save");
    expect([page.at(), title(page), document.title]).toEqual([
      "/groups/front-ends",
      "Front ends",
      "Front ends · Netboot",
    ]);
    expect(page.app.get("h1").element, "it is not made anew").toBe(head);
    page.router.back();
    await settled();
    expect(page.at(), "the old one is not gone back to").toBe("/groups");
  });

  it("changes without a question when somebody else says so, and nothing is lost that is not saved", async () => {
    const page = await open("/groups/web-servers?x=1#main");
    await page.fill("Description", "The public front ends");
    const field = page.field("Description");
    field.focus();
    const scrolls = vi.spyOn(window, "scrollTo");
    await called(page, "Front ends");
    expect([page.at(), title(page)]).toEqual(["/groups/front-ends?x=1#main", "Front ends"]);
    expect(page.app.find("dialog").exists()).toBe(false);
    expect([page.field("Name").value, field.value]).toEqual(["Front ends", "The public front ends"]);
    expect([field.isConnected, document.activeElement]).toEqual([true, field]);
    expect(scrolls).not.toHaveBeenCalled();
  });

  it("is put right when somebody goes back to the old one", async () => {
    const page = await open("/groups/web-servers");
    await page.router.push("/groups/web-servers?x");
    await called(page, "Front ends");
    expect(page.at()).toBe("/groups/front-ends?x");
    page.router.back();
    await settled();
    expect([page.at(), title(page)]).toEqual(["/groups/front-ends", "Front ends"]);
  });

  it("leaves the old one to whatever has that name by then", async () => {
    const page = await open("/groups/web-servers");
    const link = pageOf("group", { id: 6, name: "Web servers" }); // a link says so before the page knows of it
    page.server.answers["GET /groups/6"] = group(6, "Web servers", { description: "The new ones" });
    await page.router.push("/groups/web-servers?x");
    await called(page, "The old web servers");
    expect([page.at(), title(page)]).toEqual(["/groups/the-old-web-servers?x", "The old web servers"]);
    await page.router.push(link);
    await settled();
    expect([page.at(), title(page)]).toEqual(["/groups/web-servers", "Web servers"]);
    expect(page.field("Description").value).toBe("The new ones");
  });
});
