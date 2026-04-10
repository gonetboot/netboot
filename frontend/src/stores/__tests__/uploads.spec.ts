// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import { refuse, serve, type Answer } from "@/__tests__/server";
import { useToastsStore } from "@/stores/toasts";
import { useUploadsStore } from "@/stores/uploads";

const ISO = new File(["an image"], "memtest.iso");
const SEND = "PUT /media/1/image";
const ASK = "GET /media/1";

const said = (): [string, string?][] => useToastsStore().items.map(({ words, more }) => [words, more]);
const asksBeforeItCloses = (): boolean => !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));

describe("an image that this browser sends", () => {
  it("goes as it is, and the tab is not closed unasked until all of it is there", async () => {
    const { promise, resolve } = Promise.withResolvers<void>();
    const { asked } = serve({ [SEND]: () => promise });
    const uploads = useUploadsStore();
    expect(asksBeforeItCloses()).toBe(false);
    const sent = uploads.send(1, ISO);
    await flushPromises();
    expect(asked).toHaveBeenCalledWith(SEND, ISO);
    expect([uploads.going.has(1), asksBeforeItCloses()]).toEqual([true, true]);
    resolve();
    await sent;
    await flushPromises();
    expect([uploads.going.has(1), asksBeforeItCloses()]).toEqual([false, false]);
    expect(said()).toEqual([
      ["All of memtest.iso is there.", "This server does the rest by itself, so you can close this tab."],
    ]);
  });

  it.each<[string, Record<string, Answer>, string]>([
    ["what the server says", { [SEND]: refuse(409, "Nobody waits for it any more.") }, "Nobody waits for it any more."],
    [
      "what only a proxy says",
      { [SEND]: new Response("<html>", { status: 413 }) },
      "A proxy in front of this server lets no file through that is as large as this.",
    ],
    ["what the system says, when the server hung up", { [ASK]: { reason: "The disk is full." } }, "The disk is full."],
    ["that nobody hung up", { [ASK]: { reason: "" } }, "The connection broke off."],
    ["that the server is gone", {}, "Netboot does not answer."],
  ])("says why it did not get there: %s", async (_, answers, why) => {
    serve(answers);
    const uploads = useUploadsStore();
    await uploads.send(1, ISO);
    expect(said()).toEqual([["memtest.iso did not get there.", why]]);
    expect(uploads.going.size).toBe(0);
  });

  it("says nothing when somebody stopped it, here or in another browser", async () => {
    const server = serve({ [SEND]: () => new Promise(() => undefined) });
    const uploads = useUploadsStore();
    const sent = uploads.send(1, ISO);
    uploads.stop(2);
    expect(uploads.going.has(1)).toBe(true);
    uploads.stop(1);
    await sent;
    expect(uploads.going.has(1)).toBe(false);

    server.answers = { [ASK]: refuse(404, "There is no such system.") };
    await uploads.send(1, ISO);
    expect(said()).toEqual([]);
  });
});
