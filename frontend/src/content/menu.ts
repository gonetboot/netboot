// SPDX-License-Identifier: Apache-2.0

// The parts of the interface, each with the name, the icon and the colour that it has wherever it is met: in the menu, in
// the dock on a phone and at the head of its pages. A page that belongs to a part without being its first says so in its
// route (meta.part). Who can go to one is said there too (meta.role), and whoever cannot does not have it in the menu.
export interface Part {
  to: string; // the name of its route
  name: string;
  icon: string; // of Bootstrap's
  colour: string; // of _tokens.scss
  counts?: Counted; // how many of these there are is said beside it
}

export type Counted = "machines" | "groups" | "networks" | "boot_entries" | "media" | "templates";

export interface Parts {
  title?: string;
  parts: Part[];
}

export const MENU: Parts[] = [
  { parts: [{ to: "overview", name: "Overview", icon: "grid-1x2", colour: "blue" }] },
  {
    title: "Fleet",
    parts: [
      { to: "machines", name: "Machines", icon: "hdd-stack", colour: "slate", counts: "machines" },
      { to: "groups", name: "Groups", icon: "collection", colour: "violet", counts: "groups" },
      { to: "networks", name: "Networks", icon: "diagram-3", colour: "teal", counts: "networks" },
    ],
  },
  {
    title: "What they boot",
    parts: [
      { to: "boot-entries", name: "Boot entries", icon: "power", colour: "orange", counts: "boot_entries" },
      { to: "media", name: "Media", icon: "disc", colour: "gold", counts: "media" },
      { to: "templates", name: "Templates", icon: "file-earmark-code", colour: "green", counts: "templates" },
    ],
  },
];

// The settings have a menu of their own, which is there in place of the other one.
export const SETTINGS: Parts[] = [
  {
    title: "Your account",
    parts: [
      { to: "settings-account", name: "Profile", icon: "person", colour: "blue" },
      { to: "settings-sessions", name: "Sessions", icon: "laptop", colour: "teal" },
      { to: "settings-tokens", name: "API tokens", icon: "key", colour: "gold" },
      { to: "settings-api", name: "API docs", icon: "braces", colour: "violet" },
    ],
  },
  {
    title: "Server",
    parts: [
      { to: "settings-general", name: "General", icon: "sliders", colour: "slate" },
      { to: "settings-network-boot", name: "Network boot", icon: "hdd-network", colour: "orange" },
      { to: "settings-install", name: "Install defaults", icon: "card-checklist", colour: "green" },
      { to: "settings-logs", name: "Logs", icon: "journal-text", colour: "brown" },
      { to: "settings-users", name: "Users", icon: "people", colour: "violet" },
      { to: "settings-sign-in", name: "Sign-in", icon: "shield-lock", colour: "pink" },
    ],
  },
];
export const TO_SETTINGS: Part = { to: "settings-account", name: "Settings", icon: "gear", colour: "slate" };

// On a phone these are in reach of the thumb, and the rest is behind More.
export const DOCK = ["overview", "machines", "groups", "media"];
