// SPDX-License-Identifier: Apache-2.0

import { vi, type Mock } from "vitest";

import type { Me } from "@/stores/session";
import type { Status } from "@/stores/status";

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

export const NOBODY = { setup: { needed: false, open: false }, ways: [], refused: null, me: null };
export const signedIn = (me: Partial<Me> = {}): object => ({ ...NOBODY, me: { ...ALICE, ...me } });

// STATUS is what the menu asks for beside every page: a server that runs, and has nothing in it yet.
export const STATUS: Status = {
  me: { id: 1, role: "admin" },
  counts: { machines: 0, groups: 0, networks: 0, boot_entries: 0, media: 0, templates: 0 },
  http: { status: "listening", ports: [8080], why: "" },
  https: { status: "off", ports: [], why: "" },
  tftp: { status: "listening", ports: [69], why: "" },
  dhcp: { status: "off", ports: [], why: "", mode: "off", addresses: 0, in_use: 0 },
  bootloaders: { all: 5, missing: 0 },
};

export type Answer = unknown | Response | ((body: unknown) => unknown);

export interface Server {
  // "GET /auth", and what was sent with it. What the menu asks beside every page is left out: it would be in the way of
  // every test that wants to know what a page asked last.
  asked: Mock<(request: string, body?: unknown) => void>;
  answers: Record<string, Answer>; // by the same, and there to be changed on the way
}

// refuse is an answer that says no.
export function refuse(status: number, error: string, more: object = {}): Response {
  return new Response(JSON.stringify({ error, ...more }), { status });
}

// givenUp fails once whoever asked wants no answer any more, as a browser does.
const givenUp = (signal?: AbortSignal | null): Promise<never> =>
  new Promise((_, reject) => signal?.addEventListener("abort", () => reject(signal.reason as Error)));

// saves has a change of what is at this address answered with what is saved then, which is there from that moment on.
export function saves({ answers }: Server, address: string, saved: unknown): void {
  answers[`PATCH ${address}`] = () => (answers[`GET ${address}`] = saved);
}

// asking is what the status says of who asks: whoever is signed in by then, where the test has said who that is.
function asking({ answers }: Server): Partial<Status> {
  const { me } = (answers["GET /auth"] ?? {}) as { me?: Me | null };
  return me ? { me: { id: me.id, role: me.role } } : {};
}

// serve stands in for the server until the test is over. What it has no answer for it does not answer, as one that is
// not there.
export function serve(answers: Record<string, Answer>): Server {
  const asked = vi.fn<(request: string, body?: unknown) => void>();
  const server: Server = { asked, answers };
  vi.stubGlobal("fetch", async (url: string, { method, body, signal }: RequestInit) => {
    const request = `${method} ${url.replace("/api/v1", "")}`;
    const sent: unknown = typeof body === "string" ? JSON.parse(body) : (body ?? undefined);
    if (sent !== undefined) asked(request, sent);
    else if (request !== "GET /status") asked(request);
    if (!(request in server.answers)) throw new TypeError("Failed to fetch");
    const found = server.answers[request];
    const answer: unknown =
      typeof found === "function"
        ? await Promise.race([(found as (body: unknown) => unknown)(sent), givenUp(signal)])
        : found;
    if (answer instanceof Response) return answer.clone();
    if (answer === undefined) return new Response(null, { status: 204 });
    return new Response(
      JSON.stringify(request === "GET /status" ? { ...(answer as Status), ...asking(server) } : answer),
    );
  });
  return server;
}
