// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";
import { createMemoryHistory, type RouteLocationNormalized } from "vue-router";

import { NOBODY, serve, signedIn, type Answer } from "@/__tests__/server";
import { makeRouter } from "@/router";

const page = { template: "<h1>A page</h1>" };

// goTo asks for an address, on a server that says this of who is signed in, and gives back where that leads.
async function goTo(address: string, auth?: Answer): Promise<RouteLocationNormalized> {
  serve(auth ? { "GET /auth": auth } : {});
  const router = makeRouter(createMemoryHistory());
  router.addRoute({ path: "/machines", component: page });
  router.addRoute({ path: "/settings/users", component: page, meta: { role: "admin" } });
  await router.push(address);
  return router.currentRoute.value;
}

// leads says where each address leads.
async function leads(auth: Answer, ...addresses: string[]): Promise<Record<string, string>> {
  const found: Record<string, string> = {};
  for (const address of addresses) found[address] = (await goTo(address, auth)).fullPath;
  return found;
}

describe("where an address leads", () => {
  it("is to setting up, for as long as nobody has an account", async () => {
    const auth = { ...NOBODY, setup: { needed: true, open: true } };
    expect(Object.values(await leads(auth, "/machines", "/login", "/setup"))).toEqual(["/setup", "/setup", "/setup"]);
  });

  it("is to signing in, for nobody, and what was asked for comes along", async () => {
    const asked = ["/machines?q=web#3", "/", "/login", "/setup", "/first-password?next=/machines", "/login?next=//"];
    expect(await leads(NOBODY, ...asked)).toEqual({
      "/machines?q=web#3": "/login?next=/machines?q=web%233",
      "/": "/login",
      "/login": "/login",
      "/setup": "/login",
      "/first-password?next=/machines": "/login?next=/machines",
      "/login?next=//": "/login?next=//", // which is no address, and still a page
    });
  });

  it("is to a password of their own, for somebody who was given one", async () => {
    const auth = signedIn({ must_change_password: true });
    expect(await leads(auth, "/", "/machines", "/login?next=/machines")).toEqual({
      "/": "/first-password",
      "/machines": "/first-password?next=/machines",
      "/login?next=/machines": "/first-password?next=/machines",
    });
  });

  it("is where it says, for whoever is signed in, and past the door", async () => {
    const plain = ["/machines?q=web", "/settings/users", "/settings"];
    const doors = ["/login", "/login?next=/machines", "/login?next=https://elsewhere.example", "/first-password"];
    expect(await leads(signedIn(), ...plain, ...doors, "/login?next=//")).toEqual({
      "/machines?q=web": "/machines?q=web",
      "/settings/users": "/settings/users",
      "/settings": "/settings/account",
      "/login": "/",
      "/login?next=/machines": "/machines",
      "/login?next=https://elsewhere.example": "/",
      "/first-password": "/",
      "/login?next=//": "/",
    });
  });

  it("is to a page that says so, at the same address, where it takes a higher role", async () => {
    const shown = await goTo("/settings/users?q=al#2", signedIn({ role: "operator" }));
    expect([shown.name, shown.fullPath]).toEqual(["not-found", "/settings/users?q=al#2"]);
  });

  it("is where it says while the server does not, which then is for the app to tell", async () => {
    expect((await goTo("/machines")).fullPath).toBe("/machines");
  });
});
