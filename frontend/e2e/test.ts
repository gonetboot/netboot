// SPDX-License-Identifier: Apache-2.0

import { spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import net, { type AddressInfo } from "node:net";
import path from "node:path";

import { expect, test as base, type APIRequestContext, type PlaywrightWorkerArgs } from "@playwright/test";

import { signedInWith } from "./alice";

export { expect };

// For the tests that begin before anybody is signed in.
export const NOBODY = { cookies: [], origins: [] };

// make adds what a test needs to begin with, and gives its number.
export async function make(request: APIRequestContext, what: string, data: object): Promise<number> {
  const made = await request.post(`/api/v1/${what}`, { data });
  expect(made.status(), await made.text()).toBe(201);
  return ((await made.json()) as { id: number }).id;
}

// numberOf is the number that the API has something by. The page about it has its name in the address.
export async function numberOf(request: APIRequestContext, what: string, name: string): Promise<number> {
  const { items } = (await (await request.get(`/api/v1/${what}`)).json()) as { items: { id: number; name: string }[] };
  return items.find((one) => one.name === name)!.id;
}

// alpines are the versions of Alpine Linux that there are to get, the newest first.
export async function alpines(request: APIRequestContext, server = ""): Promise<string[]> {
  const store = (await (await request.get(`${server}/api/v1/media/store`)).json()) as {
    items: { id: string; releases: { version: string }[] }[];
  };
  return store.items.find(({ id }) => id === "alpine")!.releases.map(({ version }) => version);
}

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

// ownServer starts a server that only this test uses, and gives its address. Nobody has set it up. It is for what is about
// everything on a server, which the other tests would not leave alone.
type OwnServer = () => Promise<string>;

// tab is the key that goes on to whatever comes next. In Safari on a Mac that takes Option as well: Tab alone goes past
// all buttons and links there, to the next field.
type Tab = string;

export async function freePort(): Promise<number> {
  const server = net.createServer().listen(0, "127.0.0.1");
  await once(server, "listening");
  const { port } = server.address() as AddressInfo;
  server.close();
  await once(server, "close");
  return port;
}

export const test = base.extend<{ people: People; ownServer: OwnServer; tab: Tab }>({
  tab: async ({ browserName }, use) => {
    await use(process.platform === "darwin" && browserName === "webkit" ? "Alt+Tab" : "Tab");
  },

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

  ownServer: async ({}, use) => {
    const servers: ChildProcess[] = [];
    await use(async () => {
      const addr = `127.0.0.1:${await freePort()}`;
      servers.push(
        spawn(process.execPath, [path.join(import.meta.dirname, "server.mjs"), addr], {
          stdio: ["ignore", "ignore", "inherit"],
        }),
      );
      const answers = (): Promise<boolean> =>
        fetch(`http://${addr}/health`)
          .then(({ ok }) => ok)
          .catch(() => false);
      await expect.poll(answers, { message: "the server answers" }).toBe(true);
      return `http://${addr}`;
    });
    await Promise.all(
      servers.map(async (server) => {
        const ended = once(server, "exit");
        server.kill("SIGTERM");
        await ended;
      }),
    );
  },
});
