// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { nextTick } from "vue";

import { ApiError, NOT_REACHED } from "@/api/http";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useConnectionStore } from "@/stores/connection";

describe("useLoad", () => {
  it("keeps only the answer to the last read", async () => {
    const first = Promise.withResolvers<string>();
    const second = Promise.withResolvers<string>();
    const answers = [first, second];
    const { data, load } = useLoad(() => answers.shift()!.promise);
    const reads = [load(), load()];
    second.resolve("new");
    first.resolve("old");
    await Promise.all(reads);
    expect(data.value).toBe("new");
  });

  it("is done with an old read only when the newest is there", async () => {
    const second = Promise.withResolvers<string>();
    const answers = [Promise.resolve("old"), second.promise];
    const { data, load } = useLoad(() => answers.shift()!);
    const seen = load().then(() => data.value);
    void load();
    await flushPromises();
    second.resolve("new");
    expect(await seen).toBe("new");
  });

  it("does not say that an old read failed when a newer one worked", async () => {
    const first = Promise.withResolvers<string>();
    const answers = [first.promise, Promise.resolve("new")];
    const { data, error, load } = useLoad(() => answers.shift()!);
    const reads = [load(), load()];
    first.reject(new ApiError(500, "The database is down."));
    await Promise.all(reads);
    expect([data.value, error.value]).toEqual(["new", ""]);
  });

  it("says what went wrong and keeps what it had, until a read works again", async () => {
    let down = false;
    const { data, error, load } = useLoad(async () => {
      if (down) throw new ApiError(500, "The database is down.");
      return 1;
    });
    await load();
    down = true;
    await load();
    expect([data.value, error.value]).toEqual([1, "The database is down."]);
    down = false;
    await load();
    expect(error.value).toBe("");
  });

  it("leaves it to the frame to say that nobody answers, and reads again once somebody does", async () => {
    const connection = useConnectionStore();
    let there = false;
    const { data, error, load } = useLoad(async () => {
      if (!there) throw new ApiError(0, NOT_REACHED);
      return 1;
    });
    connection.returns++;
    await nextTick();
    expect(data.value).toBeUndefined();
    await load();
    expect(error.value).toBe("");
    there = true;
    connection.returns++;
    await flushPromises();
    expect(data.value).toBe(1);
  });
});

describe("useAction", () => {
  it("is busy while it runs, and does not run twice at once", async () => {
    const gate = Promise.withResolvers<void>();
    let runs = 0;
    const { run, busy } = useAction((n: number) => {
      runs += n;
      return gate.promise;
    });
    const running = run(1);
    expect(busy.value).toBe(true);
    expect(await run(1)).toBe(false);
    gate.resolve();
    expect(await running).toBe(true);
    expect([busy.value, runs]).toEqual([false, 1]);
  });

  it("says why it did not work, and about which field, until it is run again", async () => {
    const answers = [
      new ApiError(422, "name: That name is taken.", "invalid", { name: "That name is taken." }),
      new Error("x"),
    ];
    const { run, error, fields, clear } = useAction(() => Promise.reject(answers.shift()));
    expect(await run()).toBe(false);
    expect([error.value, fields.value]).toEqual(["name: That name is taken.", { name: "That name is taken." }]);
    await run();
    expect([error.value, fields.value]).toEqual(["Something went wrong on this page.", {}]);
    clear();
    expect(error.value).toBe("");
  });
});
