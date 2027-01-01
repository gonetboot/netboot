// SPDX-License-Identifier: Apache-2.0

import { call, callForAll } from "@/api/http";
import type { AnyRole, Role } from "@/content/roles";
import type { Source } from "@/content/sources";

// Everybody who can sign in here. All of it is for admins.

export interface User {
  id: number;
  username: string;
  full_name: string;
  email: string;
  role: AnyRole;
  source: Source;
  disabled: boolean; // they may not sign in
  locked_until: string | null; // after too many wrong passwords
  locked_from: string; // the place that opens last, or "" for wherever they have never signed in from
  must_change_password: boolean;
  last_sign_in_at: string | null;
  created_at: string;
}

export const getUsers = (): Promise<User[]> => callForAll("/users");
export const getUser = (id: number): Promise<User> => call("GET", `/users/${id}`);

// Somebody is given a password that they change when they first sign in, or has one in the directory, which says the rest.
export type NewUser = { username: string; password: string; role: Role } | { username: string; source: "directory" };
export const addUser = (wanted: NewUser): Promise<User> => call("POST", "/users", wanted);

export type UserChanges = Partial<Pick<User, "full_name" | "email" | "role" | "disabled">>;
export const changeUser = (id: number, changes: UserChanges): Promise<User> => call("PATCH", `/users/${id}`, changes);
export const resetPassword = (id: number, password: string): Promise<void> =>
  call("POST", `/users/${id}/password`, { password });
export const deleteUser = (id: number): Promise<void> => call("DELETE", `/users/${id}`);

// waysIn is from where people can come besides those whose password is kept here.
export async function waysIn(): Promise<Source[]> {
  const { ways } = await call<{ ways: { kind: Source; on: boolean }[] }>("GET", "/settings/sign-in");
  return ways.filter((way) => way.on).map((way) => way.kind);
}

// lockedUntil is when an account opens again that wrong passwords have locked, and null while it is open.
export function lockedUntil(user: User, now: Date): Date | null {
  const until = user.locked_until ? new Date(user.locked_until) : null;
  return until && until > now ? until : null;
}
