// SPDX-License-Identifier: Apache-2.0

import type { RouteLocationNormalized } from "vue-router";

import { ApiError, call, callForAll } from "@/api/http";
import type { Named } from "@/api/types";
import { pathOf } from "@/utils/slug";

// A page about one thing has its name in the address: /machines/web01. The server is asked by the number of it, which stays
// the same whatever somebody calls it later.

// These are the pages, by the names of their routes, and where the server has the list of what they are about.
const LISTS = {
  machine: "/machines",
  "machine-edit": "/machines",
  group: "/groups",
  "group-activity": "/groups",
  network: "/networks",
  "boot-entry": "/boot-entries",
  template: "/templates",
  snippet: "/snippets",
  "settings-user": "/users",
};
export type PageOfOne = keyof typeof LISTS;
export const isPageOfOne = (name: unknown): name is PageOfOne => typeof name === "string" && Object.hasOwn(LISTS, name);

// A username is there as it is. The server has it in small letters, and lets a directory have two that differ in a sign.
const nameIn = (page: PageOfOne, name: string): string =>
  page === "settings-user" ? name.toLowerCase() : pathOf(name);

// The numbers that belong to addresses, as far as a link has said so or one was looked up. An address that somebody types in
// is looked up anew, for that loads all of this anew.
const known = new Map<string, number>();
const at = (page: PageOfOne, name: string): string => `${LISTS[page]}/${name}`;
export const forgetAddresses = (): void => known.clear();

export interface ToPage {
  name: PageOfOne;
  params: { name: string };
}

// pageOf is the page about something, for a link to it.
export function pageOf(page: PageOfOne, { id, name }: Named): ToPage {
  const to = nameIn(page, name);
  known.set(at(page, to), id);
  return { name: page, params: { name: to } };
}

type Address = Pick<RouteLocationNormalized, "name" | "params" | "path" | "meta">;

// idAt is the number of what an address leads to, if that is known.
export const idAt = ({ name, params }: Pick<Address, "name" | "params">): number | undefined =>
  isPageOfOne(name) ? known.get(at(name, String(params.name))) : undefined;

// lookUp finds it in the list that the server has. No two of a kind have the same address there.
export async function lookUp(page: PageOfOne, name: string): Promise<number> {
  const wanted = nameIn(page, name);
  const found =
    page === "settings-user"
      ? (await callForAll<{ id: number; username: string }>(LISTS[page])).find((one) => one.username === wanted)
      : (await call<{ items: Named[] }>("GET", LISTS[page])).items.find((one) => pathOf(one.name) === wanted);
  if (!found) throw new ApiError(404, `Nothing here is called ${name}. It may have another name by now.`);
  known.set(at(page, name), found.id);
  return found.id;
}

// samePage is whether two addresses that somebody goes to are those of one page, which they also are when what it is about was
// called something else before.
export const samePage = (to: Address, from: Address): boolean =>
  to.path === from.path || (to.name === from.name && to.meta.id !== undefined && to.meta.id === from.meta.id);
