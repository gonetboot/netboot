// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { watch } from "vue";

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
afterEach(() => void vi.useRealTimers());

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

  it("is not lost for a single request that got nowhere, which is made once more", async () => {
    const connection = useConnectionStore();
    there = false;
    await ask();
    there = true;
    await vi.advanceTimersByTimeAsync(60_000);
    expect([connection.lost, connection.returns]).toEqual([null, 1]);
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

  it("has pages ask again only every few seconds while one request never gets through", async () => {
    const connection = useConnectionStore();
    // What a page does: it makes both of its requests, and both again each time the server comes back.
    let rounds = 0;
    const read = async (): Promise<void> => {
      rounds++;
      there = false;
      await ask();
      there = true;
      await ask();
    };
    watch(() => connection.returns, read);
    await read();
    await vi.advanceTimersByTimeAsync(0);
    expect(rounds, "at first it is made again at once").toBe(2);
    await vi.advanceTimersByTimeAsync(4999);
    expect(rounds).toBe(2);
    await vi.advanceTimersByTimeAsync(20_001);
    expect(rounds).toBe(7);
  });

  it.each([0, 1000])("asks nobody any more once it is over, %i ms after a request got nowhere", async (ms) => {
    const connection = useConnectionStore();
    there = false;
    await ask();
    vi.advanceTimersByTime(ms); // after a second it is just asking
    connection.$dispose();
    fetched.mockClear();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(fetched).not.toHaveBeenCalled();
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
