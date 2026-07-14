// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Machine, Named } from "@/api/types";
import type { Arch } from "@/content/methods";

// The systems that machines can boot from this server, and those that it can get. Everybody may look, and operators get
// them and remove them.

// Where one comes from: whoever publishes it, somebody's computer, an address, or an image that was put on this server.
export type Source = "mirror" | "upload" | "address" | "server";

export interface Origin {
  source: Source;
  from: string; // the address, or what the image is called
  by: string; // who got it
}

export interface System extends Origin {
  id: number;
  name: string;
  slug: string;
  system: string; // as the server knows it, or other
  version: string;
  arch: Arch;
  icon: string; // one of content/systems.ts

  // What machines can have of it. While there are no files that is nothing, and where it is from is where it is to come from.
  files: number;
  bytes: number;
  note: string; // what whoever got it should know

  // How it went the last time that somebody got it. One that was here already then came from elsewhere (again), and until
  // all of that is here machines have what they had.
  state: "coming" | "ready" | "failed";
  reason: string;
  again: Origin | null;
  came: number; // in bytes
  all: number; // or 0, while nobody knows
  unpacking: boolean; // all of it came, and these two are about what is in it
  seconds_left: number | null;
  waiting_for: string[]; // the machines that still install from what is here, which stays until they are done
  started_at: string;
  ended_at: string | null;

  boot_entry_id: number | null; // the one that came with it
  machine_count: number; // that boot it
}

export interface SystemInFull extends System {
  machines: Machine[];
  groups: Named[]; // that are set to it
  boot_entries: Named[]; // that go with it
}

// A system that the server can get.
export interface Offer {
  id: string; // or other, for whatever somebody has an image of. That has no releases.
  label: string;
  icon: string;
  mirror: boolean; // it is published for servers to fetch, and all others take an image
  releases: Release[]; // the newest first
}
export interface Release {
  version: string;
  name: string; // with that
  codename: string;
  ended: boolean; // whoever makes it has stopped looking after it
  template: Named | null; // its answer file, when there is one here
  arches: Build[];
}
export interface Build {
  arch: Arch;
  host: string; // whoever publishes it, if anybody does
  bytes: number; // or 0, when nobody knows
}

export const getSystems = (): Promise<System[]> =>
  call<{ items: System[] }>("GET", "/media").then(({ items }) => items);
export const getSystem = (id: number): Promise<SystemInFull> => call("GET", `/media/${id}`);
export const getOffers = (): Promise<Offer[]> =>
  call<{ items: Offer[] }>("GET", "/media/store").then(({ items }) => items);

// Where one is to come from. An image is only announced here, with its size, and then sent by itself (stores/uploads.ts).
export interface From {
  source: Source;
  from?: string;
  bytes?: number;
}
export interface SystemRequest extends From {
  system: string;
  version: string;
  arch: Arch;
  name?: string; // these two are for what the server does not know
  icon?: string;
}
export const addSystem = (wanted: SystemRequest): Promise<System> => call("POST", "/media", wanted);
// Without from it comes from where it did the last time.
export const getAgain = (id: number, from?: From): Promise<System> => call("POST", `/media/${id}/again`, from ?? {});
export const cancelSystem = (id: number): Promise<void> => call("POST", `/media/${id}/cancel`);
export const removeSystem = (id: number): Promise<void> => call("DELETE", `/media/${id}`);

// The images that somebody put on this server by hand, the newest first, and the folder for them.
export interface Images {
  folder: string;
  items: { name: string; bytes: number; at: string }[];
}
export const getImages = (): Promise<Images> => call("GET", "/media/images");

// What machines load before anything else.
export interface Bootloaders {
  files: { file: string; for: string; windows: boolean; here: boolean }[]; // windows: loaded only before Windows
  hosts: string[]; // who publishes them
  last: System | null; // how it went the last time that somebody got them
}
export const getBootloaders = (): Promise<Bootloaders> => call("GET", "/media/bootloaders");
export const addBootloaders = (): Promise<Bootloaders> => call("POST", "/media/bootloaders");
