// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { refuse, serve } from "@/__tests__/server";
import { idAt, isPageOfOne, lookUp, pageOf, samePage, type PageOfOne } from "@/utils/pages";

const at = (page: PageOfOne, name: string): { name: PageOfOne; params: { name: string } } => ({
  name: page,
  params: { name },
});

describe("a link to the page about something", () => {
  it("has its name in small letters, and says which number that is", () => {
    expect(pageOf("machine", { id: 5, name: "Web 01" })).toEqual(at("machine", "web-01"));
    expect(idAt(at("machine", "web-01"))).toBe(5);
    expect(idAt(at("machine-edit", "web-01")), "another page about it").toBe(5);
    expect(idAt(at("group", "web-01")), "something else that is called the same").toBeUndefined();
  });

  it("has the number of whoever is called that by now", () => {
    pageOf("machine", { id: 5, name: "web01" });
    pageOf("machine", { id: 9, name: "web01" });
    expect(idAt(at("machine", "web01"))).toBe(9);
  });

  it("has a username as it is, of which two can differ in a sign", () => {
    expect(pageOf("settings-user", { id: 2, name: "ben.ito@example.net" })).toEqual(
      at("settings-user", "ben.ito@example.net"),
    );
    pageOf("settings-user", { id: 3, name: "ben-ito" });
    pageOf("settings-user", { id: 4, name: "ben_ito" });
    expect(["ben-ito", "ben_ito"].map((name) => idAt(at("settings-user", name)))).toEqual([3, 4]);
  });
});

describe("an address that no link has led to", () => {
  it("is looked up in the list of the server", async () => {
    const items = [
      { id: 4, name: "Web server" },
      { id: 7, name: "Web Servers (old)" },
    ];
    const server = serve({ "GET /groups": { items } });
    expect(idAt(at("group", "web-servers-old"))).toBeUndefined();
    expect(await lookUp("group", "web-servers-old")).toBe(7);
    expect(idAt(at("group", "web-servers-old")), "from then on").toBe(7);
    expect(await lookUp("group-activity", "Web-Server"), "however it is written").toBe(4);
    expect(server.asked.mock.calls).toEqual([["GET /groups"], ["GET /groups"]]);
  });

  it("is looked up among all of the users, whom the server sends in parts", async () => {
    const user = (id: number): object => ({ id, username: `user${id}`, full_name: "Ben Ito" });
    const some = Array.from({ length: 500 }, (_, i) => user(i + 1));
    serve({
      "GET /users?limit=500&offset=0": { items: some, total: 501 },
      "GET /users?limit=500&offset=500": { items: [user(501)], total: 501 },
    });
    expect(await lookUp("settings-user", "User501")).toBe(501);
    await expect(lookUp("settings-user", "ben-ito"), "their name is another thing").rejects.toThrow("ben-ito");
  });

  it("is of nothing when nothing is called that, or when nobody can say", async () => {
    const server = serve({ "GET /machines": { items: [{ id: 1, name: "web01" }] } });
    await expect(lookUp("machine", "web02")).rejects.toMatchObject({
      status: 404,
      message: "Nothing here is called web02. It may have another name by now.",
    });
    server.answers["GET /machines"] = refuse(500, "The database is busy.");
    await expect(lookUp("machine", "web01")).rejects.toMatchObject({ status: 500 });
    expect(idAt(at("machine", "web01"))).toBeUndefined();
  });
});

describe("two addresses", () => {
  const address = (path: string, name: PageOfOne, id?: number): Parameters<typeof samePage>[0] => ({
    path,
    name,
    params: {},
    meta: { id },
  });

  it("are those of one page when they are the same, or are about the same", () => {
    const web01 = address("/machines/web01", "machine", 5);
    expect(samePage(web01, web01)).toBe(true);
    expect(samePage(address("/machines/web01", "machine"), web01), "while nobody knows what it is").toBe(true);
    expect(samePage(address("/machines/web09", "machine", 5), web01), "it is called something else by now").toBe(true);
    expect(samePage(address("/machines/web09", "machine", 9), web01)).toBe(false);
    expect(samePage(address("/machines/web01/edit", "machine-edit", 5), web01), "another page about it").toBe(false);
    const [one, other] = ["web08", "web09"].map((name) => address(`/machines/${name}`, "machine"));
    expect(samePage(one!, other!), "of which nobody knows what they are").toBe(false);
  });
});

it("knows which pages are about a single thing", () => {
  expect(["machine", "settings-user"].map(isPageOfOne)).toEqual([true, true]);
  expect(["machines", "toString", undefined, Symbol("machine")].map(isPageOfOne)).toEqual([false, false, false, false]);
});
