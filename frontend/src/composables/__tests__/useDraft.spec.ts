// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it, vi } from "vitest";
import { nextTick, ref } from "vue";

import { ApiError } from "@/api/http";
import { useDraft } from "@/composables/useDraft";
import { mergeLines } from "@/utils/merge";

interface Machine {
  name: string;
  comment: string;
  tags: string[];
}
const WEB: Machine = { name: "web-01", comment: "", tags: ["web"] };

describe("what is changed until it is saved", () => {
  it("is counted, and is no change any more when it is as it was", () => {
    const { draft, changed, undo } = useDraft(() => WEB, vi.fn());
    expect(changed.value).toBe(0);
    draft.value.name = "web-02";
    draft.value.tags.push("new");
    expect(changed.value).toBe(2);
    draft.value.tags.pop();
    expect(changed.value).toBe(1);
    undo();
    expect([changed.value, draft.value]).toEqual([0, WEB]);
    expect(WEB.tags, "what is saved is not written in").toEqual(["web"]);
  });

  it("is none when names are only written in another order", () => {
    const { draft, changed } = useDraft(() => ({ variables: { disk: "/dev/sda", filesystem: "xfs" } }), vi.fn());
    draft.value.variables = { filesystem: "xfs", disk: "/dev/sda" };
    expect(changed.value).toBe(0);
  });

  it("is all that is sent, and what the server makes of it is what is there then", async () => {
    const send = vi.fn<(changes: Partial<Machine>) => Promise<Machine>>();
    send.mockImplementation((changes) => Promise.resolve({ ...WEB, ...changes, name: "web-02" }));
    const { draft, changed, save } = useDraft(() => WEB, send);
    draft.value.name = " web-02 ";
    expect(await save()).toBe(true);
    expect(send).toHaveBeenCalledWith({ name: " web-02 " }, WEB);
    expect([changed.value, draft.value.name]).toEqual([0, "web-02"]);
  });

  it("can be had without saving it, and is a copy then", () => {
    const { draft, changes } = useDraft(() => WEB, vi.fn());
    expect(changes()).toEqual({});
    draft.value.tags.push("new");
    const now = changes();
    expect(now).toEqual({ tags: ["web", "new"] });
    now.tags!.push("other");
    expect(draft.value.tags).toEqual(["web", "new"]);
  });

  it("stays when it could not be saved, with what is wrong with it", async () => {
    const wrong = new ApiError(422, "name: Another machine has it.", "invalid", { name: "Another machine has it." });
    const { draft, changed, save, error, fields, undo } = useDraft(
      () => WEB,
      () => Promise.reject(wrong),
    );
    draft.value.name = "web-02";
    expect(await save()).toBe(false);
    expect([changed.value, draft.value.name]).toEqual([1, "web-02"]);
    expect([error.value, fields.value]).toEqual(["name: Another machine has it.", { name: "Another machine has it." }]);
    undo();
    expect([error.value, fields.value]).toEqual(["", {}]);
  });

  it("stays when something else is saved meanwhile, and what was left alone follows that", async () => {
    const saved = ref(WEB);
    const { draft, changed } = useDraft(() => ({ ...saved.value }), vi.fn());
    draft.value.name = "web-02";
    saved.value = { name: "web-09", comment: "In rack 4", tags: ["web"] };
    await nextTick();
    expect([changed.value, draft.value.name, draft.value.comment]).toEqual([1, "web-02", "In rack 4"]);
    saved.value = { ...saved.value, name: "web-02" };
    await nextTick();
    expect(changed.value, "somebody else had the same thought").toBe(0);
  });

  it("is kept when it is written while the rest is being saved", async () => {
    const answer = Promise.withResolvers<Machine>();
    const { draft, changed, save } = useDraft(
      () => WEB,
      () => answer.promise,
    );
    draft.value.name = "web-02";
    const saving = save();
    draft.value.name = "web-03";
    draft.value.comment = "In rack 4";
    answer.resolve({ ...WEB, name: "web-02" });
    await saving;
    expect([changed.value, draft.value.name, draft.value.comment]).toEqual([2, "web-03", "In rack 4"]);
  });
});

describe("a field that holds several things", () => {
  interface Group {
    description: string;
    variables: Record<string, string>;
    keys: string;
  }
  const WEB: Group = {
    description: "",
    variables: { disk: "/dev/sda", packages: "htop" },
    keys: "alice\nbob",
  };
  // It is read again before it is saved, and by then somebody else has saved this.
  const opened = (now: Partial<Group>) => {
    const read = vi.fn(() => Promise.resolve({ ...WEB, ...now }));
    const send = vi.fn((changes: Partial<Group>) => Promise.resolve({ ...WEB, ...now, ...changes }));
    return { read, send, ...useDraft(() => WEB, send, { read, merge: { keys: mergeLines } }) };
  };

  it("is saved with what somebody else has saved in it since", async () => {
    const page = opened({ variables: { disk: "/dev/sdb", packages: "htop" } });
    page.draft.value.variables.packages = "htop vim";
    expect(await page.save()).toBe(true);
    const both = { disk: "/dev/sdb", packages: "htop vim" };
    expect(page.send).toHaveBeenCalledExactlyOnceWith(
      { variables: both },
      { ...WEB, variables: { disk: "/dev/sdb", packages: "htop" } },
    );
    expect([page.changed.value, page.draft.value]).toEqual([0, { ...WEB, variables: both }]);
  });

  it("is put together in the way that its page says", async () => {
    const page = opened({ keys: "bob" });
    page.draft.value.keys = "alice\nbob\ncarla";
    await page.save();
    expect(page.send).toHaveBeenCalledExactlyOnceWith({ keys: "bob\ncarla" }, { ...WEB, keys: "bob" });
  });

  it("is not told again when somebody else has done the same", async () => {
    const page = opened({ variables: { disk: "/dev/sdb", packages: "htop" }, description: "Behind the proxy" });
    page.draft.value.variables.disk = "/dev/sdb";
    expect(await page.save()).toBe(true);
    expect(page.send).not.toHaveBeenCalled();
    expect([page.changed.value, page.draft.value.description]).toEqual([0, "Behind the proxy"]);
  });

  it("is not saved as long as nobody can say what is saved now", async () => {
    const page = opened({});
    page.draft.value.variables.packages = "htop vim";
    page.read.mockRejectedValueOnce(new ApiError(0, "Netboot does not answer."));
    expect(await page.save()).toBe(false);
    expect(page.send).not.toHaveBeenCalled();
    expect([page.error.value, page.changed.value]).toEqual(["Netboot does not answer.", 1]);
    expect(await page.save(), "and is saved at the next try").toBe(true);
  });
});
