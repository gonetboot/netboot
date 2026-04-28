// SPDX-License-Identifier: Apache-2.0

// What the roles are called, and what each may do, for people to read. The server sees to it with every request.
export type Role = "viewer" | "operator" | "admin";

// Somebody from outside has none once they are in none of the groups that have one here, and can't sign in.
export type AnyRole = Role | "";

export interface RoleWords {
  name: string;
  one: string; // of them, in a sentence
  colour: string;
  can: string;
}

export const ROLES: Record<Role, RoleWords> = {
  viewer: { name: "Viewer", one: "a viewer", colour: "slate", can: "Looks at everything, and changes nothing" },
  operator: {
    name: "Operator",
    one: "an operator",
    colour: "blue",
    can: "Machines, groups, networks and what they boot",
  },
  admin: {
    name: "Admin",
    one: "an admin",
    colour: "violet",
    can: "Everything, with the settings and who can sign in",
  },
};

// What there is to do here, and which role it takes at least.
export const DEEDS: { words: string; role: Role }[] = [
  { words: "Look at everything", role: "viewer" },
  { words: "Add and change machines, groups and networks", role: "operator" },
  { words: "Get systems, and write what they are sent", role: "operator" },
  { words: "Have a machine install again", role: "operator" },
  { words: "Change the settings", role: "admin" },
  { words: "Say who can sign in", role: "admin" },
];

// From the one that may do least. Each may do what those before it may.
export const RANKS = Object.keys(ROLES) as Role[];
