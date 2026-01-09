// SPDX-License-Identifier: Apache-2.0

import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError, call, errorMessage, NOT_REACHED, onAnswer, onUnauthorized } from "@/api/http";

function answer(status: number, body?: unknown): ReturnType<typeof vi.fn> {
  const fetched = vi.fn(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));
  vi.stubGlobal("fetch", fetched);
  return fetched;
}
afterEach(() => vi.unstubAllGlobals());

const failure = (asked: Promise<unknown>): Promise<ApiError> =>
  asked.then(
    () => Promise.reject(new Error("this should have failed")),
    (e: ApiError) => e,
  );

describe("call", () => {
  it("asks the API and gives back what it answered", async () => {
    const fetched = answer(200, { name: "web-01" });
    expect(await call("GET", "/machines/1")).toEqual({ name: "web-01" });
    expect(fetched).toHaveBeenCalledWith("/api/v1/machines/1", expect.objectContaining({ method: "GET", headers: {} }));
  });

  it("sends a body as JSON, and takes an empty answer for one", async () => {
    const fetched = answer(204);
    expect(await call("PUT", "/machines/1", { name: "web-02" })).toBeUndefined();
    expect(fetched).toHaveBeenCalledWith(
      "/api/v1/machines/1",
      expect.objectContaining({ body: '{"name":"web-02"}', headers: { "Content-Type": "application/json" } }),
    );
  });

  it("throws what the server says when it refuses", async () => {
    answer(422, {
      error: "name: taken",
      code: "invalid",
      fields: { name: "taken" },
      details: { a: 1 },
      request_id: "r-1",
    });
    const e = await failure(call("POST", "/machines", {}));
    expect(e).toBeInstanceOf(ApiError);
    expect([e.status, e.message, e.code, e.fields, e.details, e.requestId]).toEqual([
      422,
      "name: taken",
      "invalid",
      { name: "taken" },
      { a: 1 },
      "r-1",
    ]);
  });

  it("says that Netboot does not answer when only what stands in front of it does", async () => {
    vi.stubGlobal("fetch", async () => new Response("<h1>Bad gateway</h1>", { status: 502 }));
    expect((await failure(call("GET", "/machines"))).message).toBe(NOT_REACHED);
  });

  it("has something to say for an answer that says nothing", async () => {
    vi.stubGlobal("fetch", async () => new Response("<h1>Not here</h1>", { status: 404 }));
    expect((await failure(call("GET", "/machines"))).message).toBe("The server answered 404, and did not say why.");
  });

  it("tells whoever watches whether the server is there, also when it refuses", async () => {
    const seen: boolean[] = [];
    const stop = onAnswer((answers) => seen.push(answers));
    answer(200, {});
    await call("GET", "/machines");
    answer(503, { error: "The database does not answer.", code: "internal" });
    await failure(call("GET", "/machines"));
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("Failed to fetch")));
    await failure(call("GET", "/machines"));
    stop();
    await failure(call("GET", "/machines"));
    expect(seen).toEqual([true, true, false]);
  });

  it("says so when nobody answers", async () => {
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("Failed to fetch")));
    const e = await failure(call("GET", "/machines"));
    expect([e.status, e.message]).toEqual([0, NOT_REACHED]);
  });

  it("is given up on without a word", async () => {
    vi.stubGlobal("fetch", (_: string, { signal }: RequestInit) => Promise.reject(signal!.reason));
    const given = AbortSignal.abort();
    await expect(call("GET", "/machines", undefined, given)).rejects.toBe(given.reason);
  });

  it("tells whoever wants to know that the session has ended", async () => {
    answer(401, { error: "Sign in first." });
    const told = vi.fn();
    const stop = onUnauthorized(told);
    await failure(call("GET", "/machines"));
    stop();
    await failure(call("GET", "/machines"));
    expect(told).toHaveBeenCalledOnce();
  });
});

describe("errorMessage", () => {
  it("is what the server said, and nothing of what a script did", () => {
    expect(errorMessage(new ApiError(409, "That name is taken."))).toBe("That name is taken.");
    expect(errorMessage(new TypeError("x is undefined"))).toBe("Something went wrong on this page.");
  });
});
