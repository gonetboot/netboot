// SPDX-License-Identifier: Apache-2.0

import { expect, test as base, type APIRequestContext, type PlaywrightWorkerArgs } from "@playwright/test";

import { signedInWith } from "./alice";

export { expect };

// For the tests that begin before anybody is signed in.
export const NOBODY = { cookies: [], origins: [] };

type Place = Parameters<PlaywrightWorkerArgs["playwright"]["request"]["newContext"]>[0];

interface People {
  // add has alice make an account, and gives the password that it has until whoever it is for chooses their own. Hers is
  // everybody's, so a test that ends sessions or changes passwords needs somebody that no other test knows.
  add: (username: string, role?: string) => Promise<string>;

  // become signs the browser in as somebody like that whose password is their own already, and gives that.
  become: (username: string, role?: string) => Promise<string>;

  // elsewhere is a place where nobody is signed in: a phone, or a script.
  elsewhere: (place?: Place) => Promise<APIRequestContext>;
}

export const test = base.extend<{ people: People }>({
  people: async ({ playwright, baseURL, browserName, context }, use) => {
    const places: APIRequestContext[] = [];
    async function elsewhere(place: Place = {}): Promise<APIRequestContext> {
      places.push(await playwright.request.newContext({ baseURL, storageState: NOBODY, ...place }));
      return places.at(-1)!;
    }

    async function add(username: string, role = "operator"): Promise<string> {
      const password = "maple-harbor-lantern";
      const hers = await elsewhere({ storageState: signedInWith(browserName) });
      const made = await hers.post("/api/v1/users", { data: { username, password, role } });
      expect(made.status(), await made.text()).toBe(201);
      return password;
    }

    async function become(username: string, role?: string): Promise<string> {
      const given = await add(username, role);
      const password = "a lantern in the harbor";
      const theirs = await elsewhere();
      await expect(await theirs.post("/api/v1/auth/sign-in", { data: { username, password: given } })).toBeOK();
      await expect(await theirs.post("/api/v1/auth/password", { data: { current: given, password } })).toBeOK();
      await context.clearCookies();
      await context.addCookies((await theirs.storageState()).cookies);
      return password;
    }

    await use({ add, become, elsewhere });
    await Promise.all(places.map((place) => place.dispose()));
  },
});
