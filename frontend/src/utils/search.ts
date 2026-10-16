// SPDX-License-Identifier: Apache-2.0

import type { RouteLocationRaw } from "vue-router";

import type { Best, Found, FoundMachine } from "@/api/search";
import type { Machine, Named } from "@/api/types";
import { formatName, pictureOf, readBy } from "@/content/formats";
import { TO_SETTINGS, type Part } from "@/content/menu";
import { METHODS } from "@/content/methods";
import { wordFor } from "@/utils/machines";
import { pageOf } from "@/utils/pages";
import { count } from "@/utils/words";

// What a search finds, as it stands under the field.

// Hit is one thing that was found, or the word that there are more of them.
export interface Hit {
  key: string;
  to: RouteLocationRaw;
  name?: string;
  about: string;
  state?: string; // how a machine is doing, which only its picture says otherwise
  picture?: Picture;
}
export type Picture =
  | { machine: Machine }
  | { folder: Machine[] }
  | { system: string }
  | { sheet: string } // of an answer file, with whose installer reads it
  | { icon: string; colour?: string };

export interface Hits {
  key: string;
  title: string;
  count: number; // of all that were found, with those that are not here
  hits: Hit[];
}

const SHOWN = 5;

// partsOf is all that was found, with the pages of the settings, which the interface knows by itself.
export function partsOf(found: Found, settings: Part[], words: string): Hits[] {
  const pages = settings.filter(({ name }) => name.toLowerCase().includes(words.toLowerCase()));
  return [
    part("Machines", "machines", found.machines, (machine) => ({
      to: pageOf("machine", machine),
      about: aboutMachine(machine),
      state: wordFor(machine),
      picture: { machine },
    })),
    part("Groups", "groups", found.groups, (group) => ({
      to: pageOf("group", group),
      about: count(group.count, "machine"),
      picture: { folder: group.machines },
    })),
    part("Networks", "networks", found.networks, (network) => ({
      to: pageOf("network", network),
      about: network.subnet,
      picture: { icon: "diagram-3", colour: "teal" },
    })),
    part("Boot entries", "boot-entries", found.boot_entries, (entry) => ({
      to: pageOf("boot-entry", entry),
      about: METHODS[entry.method].name,
      picture: { system: entry.icon },
    })),
    part("Templates", "templates", found.templates, (template) => ({
      to: pageOf("template", template),
      about: readBy(template.format, template.system),
      picture: { sheet: pictureOf(template.format, template.system) },
    })),
    part(
      "Snippets",
      "snippets",
      found.snippets,
      (snippet) => ({
        to: pageOf("snippet", snippet),
        about: formatName(snippet.format),
        picture: { icon: "puzzle" },
      }),
      { name: "templates", query: { show: "snippets" } },
    ),
    part(
      TO_SETTINGS.name,
      TO_SETTINGS.to,
      { count: pages.length, items: pages.slice(0, SHOWN).map((page) => ({ ...page, id: page.to })) },
      ({ to, icon, colour }) => ({ to: { name: to }, about: TO_SETTINGS.name, picture: { icon, colour } }),
    ),
  ].filter(({ hits }) => hits.length);
}

// part is what was found of a kind. Where there are more of them, that leads to their list.
function part<T extends { id: Named["id"] | string; name: string }>(
  title: string,
  key: string,
  { count: of, items }: Best<T>,
  hit: (item: T) => Omit<Hit, "key" | "name">,
  list: RouteLocationRaw = { name: key },
): Hits {
  const hits: Hit[] = items.map((item) => ({ key: `${key}-${item.id}`, name: item.name, ...hit(item) }));
  const more = of - items.length;
  if (more) hits.push({ key: `${key}-more`, to: list, about: `and ${more.toLocaleString("en-US")} more` });
  return { key, title, count: of, hits };
}

const aboutMachine = ({ system, mac, address }: FoundMachine): string =>
  [system || "Nothing to boot yet", mac || address].filter(Boolean).join(", ");

// marked is a text in three pieces, of which the middle one is what somebody looks for. However they wrote a MAC, it is
// found in one.
export function marked(text: string, words: string): [string, string, string] {
  let at = text.toLowerCase().indexOf(words.toLowerCase());
  let long = words.length;
  const digits = words.replace(/[:.-]/g, "");
  if (at < 0 && /^[0-9a-f]+$/i.test(digits)) {
    const found = new RegExp([...digits].join(":?"), "i").exec(text);
    if (found) [at, long] = [found.index, found[0].length];
  }
  return at < 0 ? [text, "", ""] : [text.slice(0, at), text.slice(at, at + long), text.slice(at + long)];
}
