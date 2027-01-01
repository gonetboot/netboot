// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Role } from "@/content/roles";

// What somebody's own account has: the browsers they are signed in with, and the tokens that scripts act for them with.

export interface Session {
  id: number;
  browser: string; // the line that it sends with every request
  address: string;
  current: boolean; // it is the one that asks
  created_at: string;
  last_seen_at: string;
  expires_at: string;
}

export interface Token {
  id: number;
  name: string;
  prefix: string; // how it begins, to know it by
  role: Role;
  created_at: string;
  expires_at: string | null; // never
  revoked_at: string | null;
  last_used_at: string | null;
}

const items = <T>(list: { items: T[] }): T[] => list.items;

export const getSessions = (): Promise<Session[]> => call<{ items: Session[] }>("GET", "/sessions").then(items);
export const endSession = (id: number): Promise<void> => call("DELETE", `/sessions/${id}`);
export const endOtherSessions = (): Promise<void> => call("DELETE", "/sessions");

export const getTokens = (): Promise<Token[]> => call<{ items: Token[] }>("GET", "/tokens").then(items);
export const revokeToken = (id: number): Promise<void> => call("DELETE", `/tokens/${id}`);

export interface NewToken {
  name: string;
  role: Role;
  expires_at: string | null;
}
// makeToken answers with what a script has to send. It is said this once and never again.
export const makeToken = (wanted: NewToken): Promise<Token & { token: string }> => call("POST", "/tokens", wanted);

// endOf is when a token stopped working, and null while it works.
export function endOf(token: Token, now: Date): Date | null {
  if (token.revoked_at) return new Date(token.revoked_at);
  const ends = token.expires_at ? new Date(token.expires_at) : null;
  return ends && ends <= now ? ends : null;
}
