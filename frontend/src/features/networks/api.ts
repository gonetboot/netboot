// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Address, Machine, Network, NetworkSettings } from "@/api/types";

// The networks that machines are on, and who has which address there.

export interface Holder extends Address {
  machine: Machine | null; // if it is one of ours
  mac: string;
  hostname: string; // as it called itself when it asked for an address
  lease_id: number | null;
  until: string | null; // for what was given out or set aside
}
export type NetworkInFull = Network<Holder>;

export const getNetworks = (): Promise<Network[]> =>
  call<{ items: Network[] }>("GET", "/networks").then((list) => list.items);
export const getNetwork = (id: number | string): Promise<NetworkInFull> => call("GET", `/networks/${id}`);

export type NetworkRequest = Partial<NetworkSettings>;
export const addNetwork = (wanted: NetworkRequest): Promise<NetworkSettings> => call("POST", "/networks", wanted);
export const changeNetwork = (id: number, changes: NetworkRequest): Promise<NetworkSettings> =>
  call("PATCH", `/networks/${id}`, changes);
export const deleteNetwork = (id: number): Promise<void> => call("DELETE", `/networks/${id}`);

// Free is which of the addresses that nobody has are wanted: the first, or so many. They are looked for beside those of the
// machines in a group, or after another address.
export interface Free {
  count?: number;
  group_id?: number;
  after?: string;
}
export function getFree(id: number, wanted: Free = {}): Promise<string[]> {
  const query = Object.entries(wanted).flatMap(([name, value]) => (value ? [`${name}=${value}`] : []));
  const path = [`/networks/${id}/free`, query.join("&")].filter(Boolean).join("?");
  return call<{ items: string[] }>("GET", path).then(({ items }) => items);
}
// nextFree is the next address that nobody has, if there is one.
export const nextFree = (id: number): Promise<string | undefined> => getFree(id).then(([next]) => next);
export const putBack = (id: number, lease: number): Promise<void> => call("DELETE", `/networks/${id}/leases/${lease}`);

// onIt is who has an address on a network: how many machines, and how many others that DHCP gave one.
export function onIt({ addresses }: Network): { machines: number; others: number } {
  return {
    machines: new Set(addresses.map((one) => one.machine_id).filter((id) => id !== null)).size,
    others: addresses.filter((one) => one.kind === "lease" && one.machine_id === null).length,
  };
}
