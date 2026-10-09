// SPDX-License-Identifier: Apache-2.0

import { ApiError } from "@/api/http";
import type { CardRequest, MachineInFull, MachineRequest, Stage } from "@/features/machines/api";
import { mergeEntries, mergeField, mergeWhole, type Entry } from "@/utils/merge";
import { numberIn } from "@/utils/numbers";
import { same } from "@/utils/same";
import type { Values } from "@/utils/values";

// MachineDraft is a machine as it is written in the fields of a form.
export interface MachineDraft {
  name: string;
  hostname: string;
  comment: string;
  stage: Stage;
  group_id: number; // 0 for none
  boot_entry_id: number; // 0 where it boots what its group does
  template_id: number; // 0 where that comes from its group, or from what it boots
  cmdline: string;
  variables: Values;
  interfaces: CardDraft[];
}

// How an interface comes by its address: any that DHCP gives it, the same one each time, or one that it sets itself.
export type How = "dhcp" | "reserved" | "fixed";

export interface CardDraft {
  key: number; // which it is on the page, while others come and go and its name is written
  name: string;
  mac: string;
  how: How;
  network: number; // that the address is on, or that it is given the next free one of. 0 for none.
  address: string;
  gateway: string;
  dns_name: string;
  vlan: string;
  mtu: string;
  ipv6_address: string;
  ipv6_prefix: string;
  ipv6_gateway: string;
  primary: boolean; // it boots over this one
}

const written = (n: number): string => (n ? String(n) : "");

let keys = 0; // that were given out, so that no two interfaces have the same

export const draftOf = (machine: MachineInFull): MachineDraft => ({
  name: machine.name,
  hostname: machine.hostname,
  comment: machine.comment,
  stage: machine.stage,
  group_id: machine.group?.id ?? 0,
  boot_entry_id: (machine.own_choice && machine.boot_entry?.id) || 0,
  template_id: machine.own_template?.id ?? 0,
  cmdline: machine.cmdline,
  variables: machine.variables,
  interfaces: machine.interfaces.map((card) => ({
    key: ++keys,
    name: card.name,
    mac: card.mac,
    how: card.fixed ? "fixed" : card.address ? "reserved" : "dhcp",
    network: card.network?.id ?? 0,
    address: card.address,
    gateway: card.gateway,
    dns_name: card.dns_name,
    vlan: written(card.vlan),
    mtu: written(card.mtu),
    ipv6_address: card.ipv6_address,
    ipv6_prefix: written(card.ipv6_prefix),
    ipv6_gateway: card.ipv6_gateway,
    primary: card.primary,
  })),
});

// requestOf is what the server is told of a draft, or of what was changed in one.
export function requestOf(draft: Partial<MachineDraft>): MachineRequest {
  const { group_id, boot_entry_id, template_id, interfaces, ...same } = draft;
  const request: MachineRequest = { ...same };
  if (group_id !== undefined) request.group_id = group_id || null;
  if (boot_entry_id !== undefined) request.boot_entry_id = boot_entry_id || null;
  if (template_id !== undefined) request.template_id = template_id || null;
  if (interfaces) request.interfaces = interfaces.map(cardOf);
  return request;
}

function cardOf(draft: CardDraft, at: number): CardRequest {
  const { name, mac, address, gateway, dns_name, ipv6_address, ipv6_gateway, primary, how, network } = draft;
  // To the server one without an address takes whatever it is given.
  if (how !== "dhcp" && !address.trim() && !network) {
    const why = "Say which one, or which network it gets the next free one of.";
    throw new ApiError(422, why, "invalid", { [`interfaces.${at}.address`]: why });
  }
  return {
    name,
    mac,
    address,
    fixed: how === "fixed",
    next_free_on: takesNext(draft) ? network : undefined,
    gateway,
    mtu: numberIn(draft.mtu),
    dns_name,
    vlan: numberIn(draft.vlan),
    ipv6_address,
    ipv6_prefix: numberIn(draft.ipv6_prefix),
    ipv6_gateway,
    primary,
  };
}

// ---- the interfaces, of which one is always the primary one

const blank = (key: number): CardDraft => ({
  key,
  name: "",
  mac: "",
  how: "dhcp",
  network: 0,
  address: "",
  gateway: "",
  dns_name: "",
  vlan: "",
  mtu: "",
  ipv6_address: "",
  ipv6_prefix: "",
  ipv6_gateway: "",
  primary: false,
});
export const withOneMore = (cards: CardDraft[]): CardDraft[] => [...cards, blank(++keys)];

export function without(cards: CardDraft[], key: number): CardDraft[] {
  const left = cards.filter((card) => card.key !== key);
  return left.some(({ primary }) => primary) ? left : left.map((card, i) => ({ ...card, primary: i === 0 }));
}

// mergeCards puts together what was made of them here and what somebody else has saved meanwhile. By its name each of those
// is known again, and has the key that it has here.
export function mergeCards(was: CardDraft[], here: CardDraft[], now: CardDraft[]): CardDraft[] {
  const keyOf = (one: CardDraft): number => (was.find(({ name }) => name.trim() === one.name) ?? one).key;
  const there = now.map((card) => ({ ...card, key: keyOf(card) }));
  const cards = mergeEntries(byKey(was), byKey(here), byKey(there), mergeCard).map(([, card]) => card);

  // Which one is the primary one is a single thing, and there is always one.
  const primary = mergeWhole(primaryOf(was), primaryOf(here), primaryOf(there));
  const key = cards.some((card) => card.key === primary) ? primary : cards[0]?.key;
  return cards.map((card) => ({ ...card, primary: card.key === key }));
}
const byKey = (cards: CardDraft[]): Entry<CardDraft>[] => cards.map((card) => [String(card.key), card]);
const primaryOf = (cards: CardDraft[]): number | undefined => cards.find(({ primary }) => primary)?.key;

// An address goes together with its network, and with how it is come by.
function mergeCard(was: CardDraft, here: CardDraft, now: CardDraft): CardDraft {
  const addressOf = ({ how, network, address }: CardDraft): Pick<CardDraft, "how" | "network" | "address"> => ({
    how,
    network,
    address,
  });
  return { ...mergeField(was, here, now), ...mergeWhole(addressOf(was), addressOf(here), addressOf(now)) };
}

// filledIn is those of them that somebody has written something in, or that were there before.
export const filledIn = (cards: CardDraft[]): CardDraft[] => cards.filter((card) => !same(card, blank(card.key)));

// takesNext says whether one is given the next free address of a network.
export const takesNext = ({ how, network, address }: CardDraft): boolean =>
  how !== "dhcp" && network > 0 && !address.trim();

// ---- what the server would not take of it

type Wrong = Readonly<Record<string, string>>;

// about is what a refusal is of. That of an address is also of how the interface comes by it, and on which network.
function about(draft: MachineDraft, place: string): unknown {
  const [field = "", at = "", its] = place.split(".");
  if (!its) return draft[field as keyof MachineDraft];
  const card = draft.interfaces[Number(at)];
  const address = its === "address" || its === "next_free_on";
  return address ? [card?.how, card?.network, card?.address] : card?.[its as keyof CardDraft];
}

// stillWrong is what was refused of a draft as it was sent, and that nobody has changed since.
export const stillWrong = (wrong: Wrong, sent: MachineDraft, now: MachineDraft): Wrong =>
  Object.fromEntries(Object.entries(wrong).filter(([place]) => same(about(sent, place), about(now, place))));

// wrongIn is what is wrong with one of several, by its own fields.
export const wrongIn = (wrong: Wrong, place: string): Wrong =>
  Object.fromEntries(
    Object.entries(wrong).flatMap(([at, why]) =>
      at.startsWith(`${place}.`) ? [[at.slice(place.length + 1), why]] : [],
    ),
  );
