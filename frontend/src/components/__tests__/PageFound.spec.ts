// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import { useConnectionStore } from "@/stores/connection";
import { forgetAddresses } from "@/utils/pages";

const group = (id: number, name: string): object => ({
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
});
const WEB = group(3, "Web servers");
const DATABASES = group(6, "Databases");
const nothing = { items: [] };

// typed opens an address as somebody does who types it in: no link has said what its page is about.
async function typed(address: string, more: Record<string, Answer> = {}): Promise<Opened> {
  const page = await openApp("/no/such/page", {
    "GET /auth": signedIn(),
    "GET /boot-entries": nothing,
    "GET /templates": nothing,
    "GET /groups": { items: [WEB, DATABASES] },
    "GET /groups/3": WEB,
    "GET /groups/6": DATABASES,
    "GET /events?group_id=3&limit=5": nothing,
    "GET /events?group_id=6&limit=5": nothing,
    ...more,
  });
  forgetAddresses();
  page.server.asked.mockClear();
  await page.router.push(address);
  await settled();
  return page;
}
const asked = ({ server }: Opened): string[] => server.asked.mock.calls.map(([request]) => request);
const title = ({ app }: Opened): string => app.get("h1").text();

describe("an address that somebody types in", () => {
  it("has the name of what its page is about, whose number is looked up once", async () => {
    const page = await typed("/groups/databases");
    expect([title(page), document.title]).toEqual(["Databases", "Databases · Netboot"]);
    expect(asked(page).filter((request) => request.includes("/groups"))).toEqual(["GET /groups", "GET /groups/6"]);
    await page.router.push("/groups/databases?x");
    await settled();
    expect(asked(page).filter((request) => request.includes("/groups"))).toHaveLength(2);
  });

  it("is put right when it is not written as a link has it", async () => {
    const page = await typed("/groups/Web%20Servers?x=1#main");
    expect([title(page), page.at()]).toEqual(["Web servers", "/groups/web-servers?x=1#main"]);
    expect(asked(page).filter((request) => request.includes("/groups"))).toEqual(["GET /groups", "GET /groups/3"]);
  });

  it("stays about the same when the server was away, whatever is called that by then", async () => {
    const page = await typed("/groups/databases");
    page.server.answers["GET /groups"] = { items: [group(3, "Databases")] };
    useConnectionStore().returns++;
    await settled();
    expect(asked(page).filter((request) => request.includes("/groups"))).toEqual([
      "GET /groups",
      "GET /groups/6",
      "GET /groups/6",
    ]);
  });

  it("leads from one to another of the same kind", async () => {
    const page = await typed("/groups/databases");
    await page.router.push("/groups/web-servers");
    await settled();
    expect([title(page), page.at()]).toEqual(["Web servers", "/groups/web-servers"]);
  });

  it("has the way back above it while it is looked up", async () => {
    let answer: (list: object) => void = () => undefined;
    const page = await typed("/groups/databases", {
      "GET /groups": () => new Promise((resolve) => (answer = resolve)),
    });
    expect(page.app.get("main a.nb-back").attributes("href")).toBe("/groups");
    expect(page.app.get("main .nb-ghosts [role=status]").text()).toBe("Loading the page");
    answer({ items: [DATABASES] });
    await settled();
    expect(title(page)).toBe("Databases");
  });

  it("says so where nothing is called that, or not any more", async () => {
    const page = await typed("/groups/attic");
    expect(title(page)).toBe("There is nothing here");
    expect(page.app.text()).toContain("Nothing here is called attic. It may have another name by now.");
    expect(page.app.get("a.nb-back").attributes("href")).toBe("/groups");
    expect(page.app.find("main .nb-find").exists()).toBe(true);
  });

  it("says why when the list can’t be read, and tries again", async () => {
    const page = await typed("/groups/databases", { "GET /groups": refuse(500, "The database is busy.") });
    expect(page.app.get("main [role=alert]").text()).toContain("The database is busy.");
    page.server.answers["GET /groups"] = { items: [DATABASES] };
    await page.press("Try again");
    expect(title(page)).toBe("Databases");
  });
});
