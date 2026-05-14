// SPDX-License-Identifier: Apache-2.0

import type { Network } from "@/api/types";
import type { Fleet } from "@/features/machines/api";
import { macOf, wrongMAC } from "@/features/machines/macs";
import { addressTaken, holding, macTaken, nameTaken } from "@/features/machines/taken";
import { numberOf } from "@/utils/addresses";

// A list of machines as somebody has one, with one of them on each line.

export interface Line {
  at: number; // which it is, from 1
  text: string;
  name: string;
  mac: string;
  address: string; // nothing where it has none of its own
  wrong: string; // the first thing that is, and nothing with one that is fine
}

// What stands between the parts of a line is whatever the list was made with.
const BETWEEN = /[\s,;"]+/;
const UNBROKEN = /^[0-9a-f]{12}$/i; // which a name can be as well
const MEANT = /:|^[0-9a-f]{1,2}(-[0-9a-f]{1,2}){3,}$/i; // to be a MAC
const NUMBERS = /^\d+(\.\d+){2,}$/;

// The first line of a table says what is in it, and is no machine.
const isHeading = (line: string): boolean => /name/i.test(line) && /\bmac\b/i.test(line) && !/\d/.test(line);

function partsOf(text: string): Pick<Line, "name" | "mac" | "address"> & { more: string } {
  const words = text.split(BETWEEN).filter(Boolean);
  const mac =
    words.find((word) => macOf(word) && !UNBROKEN.test(word)) ??
    words.slice(1).find((word) => macOf(word)) ??
    words.find((word) => macOf(word) || MEANT.test(word)) ??
    "";
  const address = words.find((word) => NUMBERS.test(word)) ?? "";

  const others = (some: string[]): string => some.filter((word) => word !== mac && word !== address).join(" ");
  const at = mac ? words.indexOf(mac) : words.length;
  const [before, after] = [others(words.slice(0, at)), others(words.slice(at))];
  return { name: before || after, mac, address, more: before && after };
}

// saidOf has a sentence say which part of a line it is about.
const saidOf = (part: "MAC" | "address", why: string): string =>
  why.replace("this one", `this ${part}`).replace(/^This is/, `This ${part} is`);

// readList reads one, and says of each line what is wrong with it: by itself, beside those before it, or beside the machines
// that there are.
export function readList(text: string, fleet: Fleet, networks: Network[]): Line[] {
  const has = new Map<string, string>(); // whose a name, a MAC or an address is on the lines before
  const wrongWith = ({ name, mac, address, more }: ReturnType<typeof partsOf>): string => {
    const whose = (what: string): string => (has.has(what) ? `${has.get(what)} has this one.` : "");
    if (!name) return "It needs a name.";
    if (has.has(name.toLowerCase())) return `${name} is in this list twice.`;
    return (
      nameTaken(name, fleet) ||
      (!mac && "It has no MAC.") ||
      wrongMAC(mac) ||
      saidOf("MAC", whose(macOf(mac)) || macTaken(mac, fleet.items)) ||
      (address && Number.isNaN(numberOf(address)) && "An address is four numbers up to 255, such as 10.20.0.21.") ||
      saidOf("address", whose(address) || addressTaken(address, holding(address, networks), fleet.items)) ||
      (more && `Neither a MAC nor an address: ${more}.`)
    );
  };

  return text.split("\n").flatMap((written, i) => {
    if (!written.trim() || isHeading(written)) return [];
    const { more, ...parts } = partsOf(written);
    const wrong = wrongWith({ ...parts, more });
    for (const what of [parts.name.toLowerCase(), macOf(parts.mac), parts.address])
      if (what && !has.has(what)) has.set(what, parts.name);
    return [{ at: i + 1, text: written, ...parts, wrong }];
  });
}

// refusedIn is what the server would not take of a list as it was sent, by the lines that it is about. The group is that of
// all of them.
export function refusedIn(sent: Line[], wrong: Readonly<Record<string, string>>): Record<string, string> {
  return Object.fromEntries(
    Object.entries(wrong).flatMap(([place, why]) => {
      const [, at, own, , field] = place.split(".");
      const line = sent[Number(at)];
      if (!line || own === "group_id") return [];
      return [[line.text, field === "mac" ? saidOf("MAC", why) : field === "address" ? saidOf("address", why) : why]];
    }),
  );
}
