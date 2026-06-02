// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Machine, Named } from "@/api/types";
import type { Format, SnippetFormat } from "@/content/formats";
import type { Method } from "@/content/methods";

// What the one search finds.

// Those of a kind that fit best, and how many there are.
export interface Best<T> {
  count: number;
  items: T[];
}
export interface FoundMachine extends Machine {
  mac: string; // that it was found by, if it was
  address: string;
}
export interface FoundGroup extends Named {
  count: number;
  machines: Machine[]; // as many of them as its picture has room for
}
export interface FoundNetwork extends Named {
  subnet: string;
}
export interface FoundEntry extends Named {
  icon: string;
  method: Method;
}
export interface FoundTemplate extends Named {
  format: Format;
  system: string; // whose installer reads it, by the name of a picture, and nothing where nobody can say
}
export interface FoundSnippet extends Named {
  format: SnippetFormat;
}

export interface Found {
  machines: Best<FoundMachine>;
  groups: Best<FoundGroup>;
  networks: Best<FoundNetwork>;
  boot_entries: Best<FoundEntry>;
  templates: Best<FoundTemplate>;
  snippets: Best<FoundSnippet>;
}

// search finds machines by a part of their name, their MAC or their address, and everything else by its name.
export const search = (words: string): Promise<Found> => call("GET", `/search?q=${encodeURIComponent(words)}`);
