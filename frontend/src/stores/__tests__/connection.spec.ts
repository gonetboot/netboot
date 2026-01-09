// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { call } from "@/api/http";
import { useConnectionStore } from "@/stores/connection";

let there: boolean;
const fetched = vi.fn(async () => {
  if (!there) throw new TypeError("Failed to fetch");
  return new Response("{}");
});
const ask = (): Promise<unknown> => call("GET", "/machines").catch(() => undefined);

beforeEach(() => {
  vi.useFakeTimers({ now: new Date("2000-12-23T14:31:00") });
  there = true;
  fetched.mockClear();
  vi.stubGlobal("fetch", fetched);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("the connection", () => {
  it("is lost once a second try finds nobody either, and says since when", async () => {
    const connection = useConnectionStore();
    await ask();
    there = false;
    vi.setSystemTime(new Date("2000-12-23T14:35:00"));
    await ask();
    expect(connection.lost).toBeNull();
    await vi.advanceTimersByTimeAsync(1000);
    expect(connection.lost).toEqual(new Date("2000-12-23T14:31:00"));
  });

  it("is not lost for a single request that got nowhere", async () => {
    const connection = useConnectionStore();
    there = false;
    await ask();
    there = true;
    await vi.advanceTimersByTimeAsync(60_000);
    expect([connection.lost, connection.returns]).toEqual([null, 0]);
    expect(fetched).toHaveBeenCalledTimes(2); // that request, and the second try
  });

  it("keeps asking while it is lost, and counts when it comes back", async () => {
    const connection = useConnectionStore();
    there = false;
    await ask();
    await vi.advanceTimersByTimeAsync(11_000);
    expect(fetched).toHaveBeenCalledTimes(4); // the request, after 1 second, and twice after 5
    there = true;
    await vi.advanceTimersByTimeAsync(5000);
    expect([connection.lost, connection.returns]).toEqual([null, 1]);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(fetched).toHaveBeenCalledTimes(5);
  });

  it("comes back at once for whoever does not want to wait", async () => {
    const connection = useConnectionStore();
    there = false;
    await ask();
    await vi.advanceTimersByTimeAsync(1000);
    await connection.ask();
    expect(connection.lost).not.toBeNull();
    there = true;
    await connection.ask();
    expect(connection.lost).toBeNull();
  });
});
