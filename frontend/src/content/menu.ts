// SPDX-License-Identifier: Apache-2.0

// The parts of the interface, each with the name, the icon and the colour that it has wherever it is met: in the menu, in
// the dock on a phone and at the head of its pages. A page that belongs to a part without being its first says so in its
// route (meta.part).
export interface Part {
  to: string; // the name of its route
  name: string;
  icon: string; // of Bootstrap's
  colour: string; // of _tokens.scss
}

export interface Parts {
  title?: string;
  parts: Part[];
}

export const MENU: Parts[] = [{ parts: [{ to: "overview", name: "Overview", icon: "grid-1x2", colour: "blue" }] }];

// On a phone these are in reach of the thumb, and the rest is behind More.
export const DOCK = ["overview", "machines", "groups", "media"];
