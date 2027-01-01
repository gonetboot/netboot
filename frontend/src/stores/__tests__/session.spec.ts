// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { ALICE, NOBODY, refuse, serve, signedIn } from "@/__tests__/server";
import { call, NOT_REACHED } from "@/api/http";
import { useSessionStore } from "@/stores/session";

describe("the session", () => {
  it("is asked for once, however many want to know", async () => {
    const { asked } = serve({ "GET /auth": signedIn() });
    const session = useSessionStore();
    await Promise.all([session.know(), session.know()]);
    await session.know();
    expect(session.me).toEqual(ALICE);
    expect(asked).toHaveBeenCalledOnce();
  });

  it("says why it is not known, and is asked for again the next time", async () => {
    const server = serve({});
    const session = useSessionStore();
    await expect(session.know()).rejects.toThrow(NOT_REACHED);
    expect(session.trouble).toBe(NOT_REACHED);
    server.answers["GET /auth"] = refuse(500, "The database does not answer.");
    await expect(session.know()).rejects.toThrow("The database");
    expect(session.trouble).toBe("The database does not answer.");
    server.answers["GET /auth"] = NOBODY;
    await session.know();
    expect([session.trouble, session.me]).toEqual(["", null]);
  });

  it("is somebody's from signing in until signing out", async () => {
    const { asked } = serve({ "POST /auth/sign-in": ALICE, "POST /auth/sign-out": undefined });
    const session = useSessionStore();
    await session.signIn("alice", "a password", true);
    expect(session.me).toEqual(ALICE);
    expect(asked).toHaveBeenLastCalledWith("POST /auth/sign-in", {
      username: "alice",
      password: "a password",
      remember: true,
    });
    await session.signOut();
    expect(session.me).toBeNull();
  });

  it("goes on when the server could not be told of signing out, and is over when it already was", async () => {
    const server = serve({ "GET /auth": signedIn(), "POST /auth/sign-out": refuse(500, "The database is down.") });
    const session = useSessionStore();
    await session.know();
    await expect(session.signOut()).rejects.toThrow("The database is down.");
    expect(session.me).toEqual(ALICE);
    server.answers["POST /auth/sign-out"] = refuse(401, "Sign in first.");
    await session.signOut();
    expect(session.me).toBeNull();
  });

  it("reads the ways to sign in again after somebody who may have changed them, and only then", async () => {
    const way = { kind: "oidc", name: "Single sign-on" };
    const server = serve({ "GET /auth": { ...signedIn(), ways: [way] }, "POST /auth/sign-out": undefined });
    const session = useSessionStore();
    await session.know();
    await session.lookAgain();
    expect(server.asked).toHaveBeenCalledOnce();
    await session.signOut();

    // Until they can be read, those that are known have to do.
    delete server.answers["GET /auth"];
    await session.lookAgain();
    expect(session.ways).toEqual([way]);
    server.answers["GET /auth"] = { ...signedIn({ username: "ben" }), ways: [] };
    await session.lookAgain();
    expect(session.ways).toEqual([]);
    expect(session.me).toBeNull();
    await session.lookAgain();
    expect(server.asked).toHaveBeenCalledTimes(4);
  });

  it("is over once any request is told so", async () => {
    serve({ "GET /auth": signedIn(), "GET /machines": refuse(401, "Sign in first.") });
    const session = useSessionStore();
    await session.know();
    await expect(call("GET", "/machines")).rejects.toThrow("Sign in first.");
    expect(session.me).toBeNull();
  });

  it("knows what a role may do, and that nobody may do anything", async () => {
    serve({ "GET /auth": signedIn({ role: "operator" }) });
    const session = useSessionStore();
    expect(session.can("viewer")).toBe(false);
    await session.know();
    expect([session.can("viewer"), session.can("operator"), session.can("admin")]).toEqual([true, true, false]);
  });
});
