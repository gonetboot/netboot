// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { AnswerFile, BootEntry, Edition, Named, Sent } from "@/api/types";
import type { Arch, Method } from "@/content/methods";
import type { Values } from "@/utils/values";

// What machines can be told to boot. Everybody may look, and operators say what there is.

// What an entry loads is a path on this server or a whole address each time. Which of it counts is up to the method, and
// the rest is empty.
interface Loads {
  kernel: string;
  initrds: string[];
  shim: string; // vouches for the kernel where Secure Boot is on
  cmdline: string;
  files: Values; // by the names that Windows looks for
  wimboot_args: string;
  image: string;
  script: string;
}
export interface EntryInFull extends BootEntry, Loads {
  variables: Values; // that its answer file is told
  hidden_variables: string[]; // the names of those that are secret, for whoever may not read them
  groups: Named[]; // that are set to it
  created_at: string;
  updated_at: string;
}

export const getEntries = (): Promise<BootEntry[]> =>
  call<{ items: BootEntry[] }>("GET", "/boot-entries").then(({ items }) => items);
export const getEntry = (id: number | string): Promise<EntryInFull> => call("GET", `/boot-entries/${id}`);

// getEditions is what an entry of Windows can install. There are none to choose from where its image is not on this server.
export const getEditions = (id: number): Promise<Edition[]> =>
  call<{ items: Edition[] }>("GET", `/boot-entries/${id}/editions`).then(({ items }) => items);

// What is left out stays as it is, and is empty in a new one.
export interface EntryRequest extends Partial<Loads> {
  name?: string;
  slug?: string;
  description?: string;
  icon?: string;
  arch?: Arch;
  method?: Method;
  template_id?: number | null; // null for none
  variables?: Values;
}
export const addEntry = (wanted: EntryRequest): Promise<EntryInFull> => call("POST", "/boot-entries", wanted);
export const changeEntry = (id: number, changes: EntryRequest): Promise<EntryInFull> =>
  call("PATCH", `/boot-entries/${id}`, changes);
// What a machine would be sent with these changes, which nothing is saved of. Without a machine it is one that is made up.
export const previewEntry = (id: number, changes: EntryRequest, machine?: number): Promise<Sent> =>
  call("POST", `/boot-entries/${id}/preview`, { machine_id: machine, changes });
export const deleteEntry = (id: number): Promise<void> => call("DELETE", `/boot-entries/${id}`);

export const getAnswerFiles = (): Promise<AnswerFile[]> =>
  call<{ items: AnswerFile[] }>("GET", "/templates").then(({ items }) => items);
