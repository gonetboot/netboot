// SPDX-License-Identifier: Apache-2.0

import type { SnippetFormat } from "@/content/formats";

// The parts of an answer file have a picture each, by what the server calls the section of the format that they are about.
export interface Look {
  icon: string;
  colour: string;
}

const LOOKS: Record<string, Look> = {
  localisation: { icon: "translate", colour: "blue" },
  language: { icon: "translate", colour: "blue" },
  network: { icon: "ethernet", colour: "teal" },
  domain: { icon: "diagram-3-fill", colour: "teal" },
  mirror: { icon: "cloud-arrow-down-fill", colour: "slate" },
  accounts: { icon: "person-fill", colour: "violet" },
  identity: { icon: "tag-fill", colour: "violet" },
  security: { icon: "shield-lock-fill", colour: "orange" },
  clock: { icon: "clock-fill", colour: "orange" },
  remote: { icon: "display", colour: "orange" },
  partitioning: { icon: "device-hdd-fill", colour: "gold" },
  storage: { icon: "device-hdd-fill", colour: "gold" },
  packages: { icon: "box-seam-fill", colour: "brown" },
  software: { icon: "box-seam-fill", colour: "brown" },
  files: { icon: "file-earmark-text-fill", colour: "brown" },
  bootloader: { icon: "power", colour: "pink" },
  start: { icon: "power", colour: "pink" },
  system: { icon: "gear-fill", colour: "pink" },
  post: { icon: "check2-circle", colour: "green" },
  scripts: { icon: "check2-circle", colour: "green" },
  commands: { icon: "terminal-fill", colour: "green" },
  mode: { icon: "sliders", colour: "slate" },
  installer: { icon: "sliders", colour: "slate" },
  install: { icon: "sliders", colour: "slate" },
  ignition: { icon: "sliders", colour: "slate" },
  // An AutoYaST profile has its language, its keyboard and its clock in one of that name.
  "autoyast system": { icon: "translate", colour: "blue" },
};
const OTHER: Look = { icon: "text-left", colour: "slate" };

export const lookOfSection = (format: SnippetFormat, section: string): Look =>
  LOOKS[`${format} ${section}`] ?? LOOKS[section] ?? OTHER;
