// SPDX-License-Identifier: Apache-2.0

import { vi, type Mock } from "vitest";

import type { Me } from "@/stores/session";

// A server for the tests, which gives each request the answer that the test has for it.

export const ALICE: Me = {
  id: 1,
  username: "alice",
  full_name: "Alice Moreau",
  email: "alice@example.net",
  role: "admin",
  source: "local",
  must_change_password: false,
  created_at: "2000-09-14T09:00:00Z",
};

export const NOBODY = { setup: { needed: false, open: false }, me: null };
export const signedIn = (me: Partial<Me> = {}): object => ({ ...NOBODY, me: { ...ALICE, ...me } });

export type Answer = unknown | Response | ((body: unknown) => unknown);

export interface Server {
  asked: Mock<(request: string, body?: unknown) => void>; // "GET /auth", and what was sent with it
  answers: Record<string, Answer>; // by the same, and there to be changed on the way
}

// refuse is an answer that says no.
export function refuse(status: number, error: string, more: object = {}): Response {
  return new Response(JSON.stringify({ error, ...more }), { status });
}

// serve stands in for the server until the test is over. What it has no answer for it does not answer, as one that is
// not there.
export function serve(answers: Record<string, Answer>): Server {
  const asked = vi.fn<(request: string, body?: unknown) => void>();
  const server: Server = { asked, answers };
  vi.stubGlobal("fetch", async (url: string, { method, body }: RequestInit) => {
    const request = `${method} ${url.replace("/api/v1", "")}`;
    const sent: unknown = body ? JSON.parse(body as string) : undefined;
    if (sent === undefined) asked(request);
    else asked(request, sent);
    if (!(request in server.answers)) throw new TypeError("Failed to fetch");
    const found = server.answers[request];
    const answer: unknown = typeof found === "function" ? await (found as (body: unknown) => unknown)(sent) : found;
    if (answer instanceof Response) return answer.clone();
    return answer === undefined ? new Response(null, { status: 204 }) : new Response(JSON.stringify(answer));
  });
  return server;
}
