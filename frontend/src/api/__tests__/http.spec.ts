// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";

import {
  ApiError,
  call,
  callForAll,
  errorMessage,
  NOT_REACHED,
  onAnswer,
  onChange,
  onUnauthorized,
  question,
} from "@/api/http";

function answer(status: number, body?: unknown): ReturnType<typeof vi.fn> {
  const fetched = vi.fn(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));
  vi.stubGlobal("fetch", fetched);
  return fetched;
}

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

  it("sends a file as it is, and a form with some", async () => {
    const fetched = answer(204);
    const file = new File(["an image"], "memtest.iso");
    await call("PUT", "/media/1/image", file);
    expect(fetched).toHaveBeenCalledWith("/api/v1/media/1/image", expect.objectContaining({ body: file, headers: {} }));
    const form = new FormData();
    form.append("file", file);
    await call("POST", "/drivers", form);
    expect(fetched).toHaveBeenCalledWith("/api/v1/drivers", expect.objectContaining({ body: form, headers: {} }));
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

  it.each([
    [502, "<h1>Bad gateway</h1>"],
    [404, "404 page not found\n"], // which one says that does not know yet that Netboot is there again
    [200, "<!doctype html><title>Sign in to go on</title>"],
  ])("says that Netboot does not answer when only what stands in front of it does (%i)", async (status, words) => {
    vi.stubGlobal("fetch", async () => new Response(words, { status }));
    const seen: boolean[] = [];
    onTestFinished(onAnswer((answers) => seen.push(answers)));
    const e = await failure(call("GET", "/machines"));
    expect([e.status, e.message, seen]).toEqual([0, NOT_REACHED, [false]]);
  });

  it("knows a refusal of Netboot from that of a proxy", async () => {
    answer(404, { error: "This machine is not here.", code: "not_found" });
    const e = await failure(call("GET", "/machines/7"));
    expect([e.status, e.message]).toEqual([404, "This machine is not here."]);
  });

  it("has something to say for an answer that says nothing", async () => {
    vi.stubGlobal("fetch", async () => new Response("<h1>Not for you</h1>", { status: 403 }));
    expect((await failure(call("GET", "/machines"))).message).toBe("The server answered 403, and did not say why.");
  });

  it.each([
    [413, "The server answered 413, and did not say why."],
    [200, NOT_REACHED],
  ])("goes by the status of an answer that breaks off (%i)", async (status, says) => {
    const broken = (): ReadableStream =>
      new ReadableStream({ start: (body) => body.error(new TypeError("network error")) });
    vi.stubGlobal("fetch", async () => new Response(broken(), { status }));
    expect((await failure(call("GET", "/machines"))).message).toBe(says);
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

  it("is given up on without a word while the answer is on its way", async () => {
    const stop = new AbortController();
    const half = new ReadableStream({
      start: (body) => stop.signal.addEventListener("abort", () => body.error(stop.signal.reason)),
    });
    vi.stubGlobal("fetch", async () => new Response(half));
    const seen = vi.fn();
    onTestFinished(onAnswer(seen));
    const asked = call("GET", "/machines", undefined, stop.signal);
    stop.abort(new Error("nobody wants to know any more"));
    await expect(asked).rejects.toBe(stop.signal.reason);
    expect(seen).not.toHaveBeenCalled();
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

describe("a server that says nothing", () => {
  // The clock of the browser is not that of a test, so time goes by here.
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(AbortSignal, "timeout").mockImplementation((ms) => {
      const late = new AbortController();
      setTimeout(() => late.abort(), ms);
      return late.signal;
    });
  });
  afterEach(() => vi.useRealTimers());

  // Nothing comes of what it was asked, or no more than a beginning.
  const never = (_: string, { signal }: RequestInit): Promise<Response> =>
    new Promise((_, reject) => signal?.addEventListener("abort", () => reject(signal.reason as Error)));
  const begins = async (_: string, { signal }: RequestInit): Promise<Response> =>
    new Response(
      new ReadableStream({ start: (body) => signal?.addEventListener("abort", () => body.error(signal.reason)) }),
    );

  it("does not keep whoever is writing, and is told of no change", async () => {
    vi.stubGlobal("fetch", never);
    const over = vi.fn<(e: ApiError) => void>();
    void failure(question("/formats/preseed/read", {})).then(over);
    await vi.advanceTimersByTimeAsync(9_999);
    expect(over).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(over.mock.calls[0]![0].message).toBe(NOT_REACHED);

    const changed = vi.fn();
    const stop = onChange(changed);
    vi.stubGlobal("fetch", () => Promise.resolve(Response.json({})));
    await question("/formats/preseed/read", {});
    expect(changed).not.toHaveBeenCalled();
    await call("POST", "/machines", {});
    expect(changed).toHaveBeenCalledOnce();
    stop();
  });

  it.each([
    ["GET", 20, never],
    ["GET", 20, begins],
    ["DELETE", 9, never],
    ["POST", 9, begins],
  ] as const)("is waited for no longer than it can take: %s, %i seconds", async (method, seconds, fetched) => {
    vi.stubGlobal("fetch", fetched);
    const over = vi.fn<(e: ApiError) => void>();
    void failure(call(method, "/machines/1")).then(over);
    await vi.advanceTimersByTimeAsync(seconds * 1000 - 1);
    expect(over).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(over.mock.lastCall?.[0].message).toBe(NOT_REACHED);
  });

  it("has two minutes for what is done, for as long as it says that it is there", async () => {
    const health = vi.fn(async () => new Response(JSON.stringify({ error: "The database is gone" }), { status: 503 }));
    vi.stubGlobal("fetch", (url: string, init: RequestInit) => (url === "/health" ? health() : never(url, init)));
    const over = vi.fn<(e: ApiError) => void>();
    void failure(call("POST", "/settings/sign-in/try", {})).then(over);
    await vi.advanceTimersByTimeAsync(119_999);
    expect(over).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(over.mock.lastCall?.[0].message).toBe(NOT_REACHED);
    const asked = health.mock.calls.length;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(health, "nobody waits any more").toHaveBeenCalledTimes(asked);
  });

  it("is not asked whether it is there once it has answered", async () => {
    const fetched = vi.fn<(url: string) => Promise<Response>>(async () => Response.json({}));
    vi.stubGlobal("fetch", fetched);
    await call("POST", "/machines", {});
    await vi.advanceTimersByTimeAsync(60_000);
    expect(fetched.mock.calls.map(([url]) => url)).toEqual(["/api/v1/machines"]);
  });

  it("has as long as it takes for a file, and whoever sends it can stop", async () => {
    vi.stubGlobal("fetch", never);
    const over = vi.fn();
    const stop = new AbortController();
    void call("PUT", "/media/1/image", new File(["an image"], "memtest.iso"), stop.signal).catch(over);
    await vi.advanceTimersByTimeAsync(24 * 60 * 60 * 1000);
    expect(over).not.toHaveBeenCalled();
    stop.abort();
    await vi.advanceTimersByTimeAsync(0);
    expect(over).toHaveBeenCalledWith(stop.signal.reason);
  });
});

describe("callForAll", () => {
  // A list of so many, as the server sends it: in parts of no more than 500.
  function listOf(many: number): ReturnType<typeof vi.fn> {
    const all = Array.from({ length: many }, (_, i) => i);
    const fetched = vi.fn(async (url: string) => {
      const from = Number(new URL(url, "http://netboot").searchParams.get("offset"));
      return new Response(JSON.stringify({ items: all.slice(from, from + 500), total: many }));
    });
    vi.stubGlobal("fetch", fetched);
    return fetched;
  }

  it("reads a list to its end, however long it is", async () => {
    const fetched = listOf(1100);
    const all = await callForAll<number>("/machines");
    expect([all.length, all[0], all.at(-1)]).toEqual([1100, 0, 1099]);
    expect(fetched.mock.calls.map(([url]) => url as string)).toEqual([
      "/api/v1/machines?limit=500&offset=0",
      "/api/v1/machines?limit=500&offset=500",
      "/api/v1/machines?limit=500&offset=1000",
    ]);
  });

  it("asks no more than once where that is all, and gives up where there is less than was said", async () => {
    const short = listOf(3);
    expect(await callForAll("/machines")).toEqual([0, 1, 2]);
    expect(short).toHaveBeenCalledOnce();
    const less = answer(200, { items: [], total: 7 });
    expect(await callForAll("/machines")).toEqual([]);
    expect(less).toHaveBeenCalledOnce();
  });
});

describe("errorMessage", () => {
  it("is what the server said, and nothing of what a script did", () => {
    expect(errorMessage(new ApiError(409, "That name is taken."))).toBe("That name is taken.");
    expect(errorMessage(new TypeError("x is undefined"))).toBe("Something went wrong on this page.");
  });
});
