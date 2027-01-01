// SPDX-License-Identifier: Apache-2.0

import type { EventKind, Happened } from "@/content/events";
import type { Format } from "@/content/formats";
import type { Arch, Method } from "@/content/methods";
import type { State } from "@/content/states";

// What several features read.

// Something that is only named, to choose it by or to lead to it.
export interface Named {
  id: number;
  name: string;
}

// A part of this server that machines ask for something, as it is in truth and whatever the settings say.
export interface Service {
  status: "off" | "starting" | "listening" | "failed";
  why: string; // it does not run although it is meant to, in words
}

// How it answers DHCP: not at all, beside another server that does, or in place of one.
export type DhcpMode = "off" | "proxy" | "server";

// What a machine would be sent when it boots. What installs nothing by itself has no answer file.
export interface Sent {
  script: SentFile;
  answers: SentFile | null;
}
export interface SentFile {
  text: string;
  error: string; // why there is none
}

// An answer file, to choose it by.
export interface AnswerFile extends Named {
  format: Format;
}

// The answer file that a machine gets, and who has chosen that.
export interface ItsFile extends AnswerFile {
  from: "boot_entry" | "group" | "machine";
  wrong: string; // why its installer cannot read it, where that is known
}

// Something that machines can be told to boot, as the list of them has it.
export interface BootEntry {
  id: number;
  name: string;
  slug: string; // what it is stored as
  description: string;
  icon: string; // one of content/systems.ts
  arch: Arch;
  method: Method;
  lacks: string[]; // what is still to be said before a machine can boot it
  installs: boolean; // by itself, and does not only start
  template: AnswerFile | null; // that has it do so, for each machine that has no other one
  reads: Format | "" | null; // what its installer reads, where anybody can say. Null is for what takes no answer file.
  usual_minutes: number | null; // that it takes to install here, if any install of it has ended
  machines: Machine[]; // that boot it, by their own choice or their group's
}

// One of the systems that an image of Windows can install.
export interface Edition {
  number: number; // its place in the image
  key: string; // what a choice is kept as
  title: string;
}

// A machine as every page shows it: what it boots, and how it is doing.
export interface Machine {
  id: number;
  name: string;
  group_id: number | null;
  // By its own choice or its group's. The icon and the name are that entry's.
  boot_entry_id: number | null;
  icon: string;
  system: string;
  template: ItsFile | null; // that answers its installer
  installs: boolean; // that installs by itself then, and does not only start
  usual_minutes: number | null; // that it takes to install here, if any install of it has ended
  state: State;
  at: string | null; // when it began to install, or when that ended
  percent: number; // how far an install has come
  minutes_left: number | null; // if anybody can say
  lacks: string[]; // what its boot entry has not, when it cannot boot
  reason: string; // why its installer stopped or never began, or why it cannot boot although nothing is missing
  last_install: string; // what that was of, which may be something else than what it boots now
  installed_at: string | null;
}

// Something that happened to a machine, or that it did.
export interface MachineEvent extends Happened {
  id: number;
  at: string;
  kind: EventKind;
  machine: Machine | null; // as it is now, and nothing for one that nobody has added
  mac: string; // by which that one is known
  address: string; // that it asked from
}

// What an address is in use for.
export type AddressKind =
  | "network" // the first of a network, which stands for the whole of it
  | "broadcast" // the last, which is everybody on it
  | "gateway"
  | "name_server" // which nobody is given, and a machine can be told to have
  | "server" // this one
  | "machine" // it is set to have it
  | "lease" // given out by DHCP, to a machine or to somebody who is none of ours
  | "aside"; // given to nobody for a while, because something else answered to it

export interface Address {
  address: string;
  kind: AddressKind;
  machine_id: number | null;
}

// What machines on a network are told.
export interface NetworkSettings {
  name: string;
  comment: string;
  subnet: string; // as in 10.20.0.0/24
  gateway: string;
  name_servers: string[];
  domain: string;
  mtu: number; // 0 where they are told none
  range_from: string; // what is given out here, both of them included, and nothing where none is
  range_to: string;
}

// A network, with those of its addresses that are in use.
export interface Network<A extends Address = Address> extends NetworkSettings {
  id: number;
  addresses: A[];
}
