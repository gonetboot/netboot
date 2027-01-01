// SPDX-License-Identifier: Apache-2.0

import { mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import AskWindow from "@/components/AskWindow.vue";

const ask = (more: object = {}): VueWrapper =>
  mount(AskWindow, {
    props: {
      title: "Delete web-01?",
      act: "Delete it",
      will: [
        { icon: "trash", what: "Its settings are gone", bad: true },
        { icon: "hdd", what: "Its disk stays as it is", more: "Nothing is wiped." },
      ],
      ...more,
    },
    slots: { default: "It was added on December 1." },
    attachTo: document.body,
  });

describe("a window that asks", () => {
  it("says what it is about and all that will change, and begins where Enter does no harm", () => {
    const window = ask();
    const dialog = window.get("dialog");
    expect(window.get(`#${dialog.attributes("aria-labelledby")}`).text()).toBe("Delete web-01?");
    expect(window.get("p").text()).toBe("It was added on December 1.");
    expect(window.get("h3").text()).toBe("What will change");
    expect(window.findAll(".nb-will li").map((one) => one.text())).toEqual([
      "Its settings are gone",
      "Its disk stays as it isNothing is wiped.",
    ]);
    expect(window.findAll(".nb-disc-bad")).toHaveLength(1);
    expect(document.activeElement?.textContent).toBe("Cancel");
  });

  it("asks to be closed, or for it to be done", async () => {
    const window = ask({ danger: true });
    const [cancel, act] = window.findAll("button");
    expect(act!.classes()).toContain("btn-danger");
    await act!.trigger("click");
    expect(window.emitted("act")).toHaveLength(1);
    expect(window.emitted("close")).toBeUndefined();
    await cancel!.trigger("click");
    expect(window.emitted("close")).toHaveLength(1);
  });

  it("waits while it is being done, and says when that did not work", async () => {
    const window = ask({ busy: true });
    expect(window.findAll("button").map((one) => one.attributes("disabled"))).toEqual(["", ""]);
    await window.get("dialog").trigger("cancel");
    expect(window.emitted("close")).toBeUndefined();
    await window.setProps({ busy: false, error: "It is installing. Wait for it, or stop it first." });
    expect(window.get("[role=alert]").text()).toBe("It is installing. Wait for it, or stop it first.");
    expect(window.findAll("button").map((one) => one.attributes("disabled"))).toEqual([undefined, undefined]);
  });
});
