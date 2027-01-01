// SPDX-License-Identifier: Apache-2.0

import type { AddressKind, Network } from "@/api/types";
import type { Fleet, Listed } from "@/features/machines/api";
import { macOf } from "@/features/machines/macs";
import { blockOf, holds, numberOf } from "@/utils/addresses";

// What no other machine can have, because one has it already. It is said while somebody writes it, in the words of the
// server, which has the last one: it knows of more than these lists have. Which machine this is about is me, if there is
// one yet.

export function nameTaken(name: string, { items, groups }: Fleet, me?: number): string {
  const called = name.trim().toLowerCase();
  const is = items.find((other) => other.id !== me && other.name.toLowerCase() === called);
  if (!is) return "";
  const group = groups.find(({ id }) => id === is.group_id);
  return `${is.name} is already a machine${group ? `, in ${group.name}` : ""}.`;
}

export function macTaken(written: string, machines: Listed[], me?: number): string {
  const mac = macOf(written);
  const whose = mac && machines.find((other) => other.id !== me && other.mac === mac);
  return whose ? `${whose.name} has this one.` : "";
}

const RESERVED: Partial<Record<AddressKind, string>> = {
  network: "network address",
  broadcast: "broadcast address",
  gateway: "gateway",
};

export function addressTaken(written: string, on: Network | undefined, machines: Listed[], me?: number): string {
  const address = written.trim();
  const is = on?.addresses.find((one) => one.address === address);
  const reserved = is && RESERVED[is.kind];
  if (reserved) return `This is the ${reserved} of ${on!.name}.`;
  if (is?.kind === "server") return "Netboot itself has this one.";
  // One that was only given out for a while is nobody's to keep.
  if (is?.kind !== "machine" || is.machine_id === me) return "";
  const whose = machines.find(({ id }) => id === is.machine_id);
  return whose ? `${whose.name} has this one.` : "";
}

// ---- on which network

// holding is the network that an address is on, if it is on one that is known here.
export function holding(address: string, networks: Network[]): Network | undefined {
  const n = numberOf(address);
  return networks.find(({ subnet }) => {
    const block = blockOf(subnet);
    return block && holds(block, n);
  });
}

// usualFor is the network that a machine is most likely on: the only one there is, or the one that most of its group boot
// over.
export function usualFor(group: number, networks: Network[], machines: Listed[]): Network | undefined {
  if (networks.length < 2) return networks[0];
  const theirs = machines.filter(({ group_id, address }) => group && group_id === group && address);
  const on = Map.groupBy(theirs, ({ address }) => holding(address, networks));
  on.delete(undefined);
  return [...on].toSorted(([, a], [, b]) => b.length - a.length)[0]?.[0];
}
