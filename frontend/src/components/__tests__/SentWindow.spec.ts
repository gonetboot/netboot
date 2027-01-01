// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import { ApiError, NOT_REACHED } from "@/api/http";
import type { Named, Sent } from "@/api/types";
import SentWindow from "@/components/SentWindow.vue";

const file = (text: string, error = ""): { text: string; error: string } => ({ text, error });
const SCRIPT = file("#!ipxe\nboot\n");
const UPCASE = "The answer file debian-preseed can’t be filled in. There is no filter called “upcase”.";

type Read = (machine: number) => Promise<Sent>;
async function open(read: Read, machines?: Named[]): Promise<VueWrapper> {
  const at = mount(SentWindow, {
    props: { title: "What web01 is sent", read, machines },
    attachTo: document.body,
  });
  await flushPromises();
  return at;
}
const press = async (at: VueWrapper, name: string): Promise<void> =>
  at
    .findAll("button")
    .find((one) => one.text() === name)!
    .trigger("click");
const lines = (at: VueWrapper): string[] => at.findAll(".nb-code:not(.invisible) li").map((line) => line.text());
const shown = (at: VueWrapper): [string[], string?] => [lines(at), at.get("[role=region]").attributes("aria-label")];

describe("what a machine is sent", () => {
  it("is its boot script, and its answer file if it has one", async () => {
    const at = await open(() => Promise.resolve({ script: SCRIPT, answers: file("d-i a string b\n") }));
    expect(at.get("header").text()).toBe(
      "What web01 is sentThe first thing it asks for: a short script that says what to load.",
    );
    expect(shown(at)).toEqual([["#!ipxe", "boot"], "Boot script"]);
    await press(at, "Answer file");
    expect(at.get("header p").text()).toBe(
      "Its installer’s questions, answered. This is the file with this machine’s own values in it.",
    );
    expect(shown(at)).toEqual([["d-i a string b"], "Answer file"]);
    expect(at.find("select").exists(), "whom it is written for is in the title").toBe(false);
    await at.get(".nb-close").trigger("click");
    expect(at.emitted("close")).toHaveLength(1);
  });

  it("is the script alone where nothing answers for it", async () => {
    const at = await open(() => Promise.resolve({ script: SCRIPT, answers: null }));
    expect(at.findAll("button").map((one) => one.text())).toEqual(["", "Copy"]);
  });

  it("is written for each machine that boots the same, and for one that is made up", async () => {
    const asked = vi.fn<Read>((id) => Promise.resolve({ script: file(`# for ${id}\n`), answers: null }));
    const at = await open(asked, [
      { id: 7, name: "web01" },
      { id: 9, name: "web02" },
    ]);
    const who = at.get("select");
    expect(who.findAll("option").map((one) => one.text())).toEqual([
      "Written for an example machine",
      "Written for web01",
      "Written for web02",
    ]);
    expect([lines(at), at.get("header p").text()]).toEqual([
      ["# for 7"],
      "The boot script, with the machine’s own values in it.",
    ]);
    await who.setValue(0);
    await flushPromises();
    expect(lines(at)).toEqual(["# for 0"]);
    expect((await open(asked, [])).get("select").element.value, "when nobody boots it yet").toBe("0");
  });

  it("is why it can’t be written, and there is nothing to copy then", async () => {
    const at = await open(() => Promise.resolve({ script: file("", UPCASE), answers: file("", UPCASE) }));
    expect(at.get(".alert").text()).toBe(`${UPCASE} A machine is sent to its own disk until that is put right.`);
    expect(at.findAll("button").map((one) => one.text())).toEqual(["", "Boot script", "Answer file"]);
  });

  it("is not there, which is said", async () => {
    const read = vi.fn<Read>().mockRejectedValue(new ApiError(404, "There is no such machine."));
    const at = await open(read, [{ id: 7, name: "web01" }]);
    expect([at.get("[role=alert]").text(), lines(at)]).toEqual(["There is no such machine.", []]);
    read.mockResolvedValue({ script: SCRIPT, answers: null });
    await at.get("select").setValue(0);
    await flushPromises();
    expect([at.find("[role=alert]").exists(), lines(at)]).toEqual([false, ["#!ipxe", "boot"]]);
  });

  it("never stands under the name of another one, however long that one’s takes", async () => {
    const answers = new Map<number, PromiseWithResolvers<Sent>>();
    const at = await open(
      (id) => {
        if (id === 7) return Promise.resolve({ script: file("# for 7\n"), answers: null });
        answers.set(id, Promise.withResolvers());
        return answers.get(id)!.promise;
      },
      [
        { id: 7, name: "web01" },
        { id: 9, name: "web02" },
      ],
    );
    const pick = async (id: number): Promise<void> => {
      await at.get("select").setValue(id);
      await flushPromises();
    };
    const copies = (): boolean =>
      at.findAll("button").some((one) => one.text() === "Copy" && !("disabled" in one.attributes()));
    expect([lines(at), copies()]).toEqual([["# for 7"], true]);

    await pick(9);
    expect([at.find("dialog").exists(), lines(at), copies(), at.get("p[role=status]").text()]).toEqual([
      true,
      [],
      false,
      "Filling it in",
    ]);
    answers.get(9)!.reject(new ApiError(422, UPCASE));
    await flushPromises();
    expect([at.get("[role=alert]").text(), copies()]).toEqual([UPCASE, false]);

    await pick(0);
    expect([at.find("[role=alert]").exists(), lines(at), copies()]).toEqual([false, [], false]);
    answers.get(0)!.resolve({ script: file("# for 0\n"), answers: null });
    await flushPromises();
    expect([lines(at), copies()]).toEqual([["# for 0"], true]);
  });

  it("is not opened while Netboot does not answer, which the page says", async () => {
    const at = await open(() => Promise.reject(new ApiError(0, NOT_REACHED)));
    expect([at.find("dialog").exists(), at.emitted("close")]).toEqual([false, [[]]]);
  });
});
