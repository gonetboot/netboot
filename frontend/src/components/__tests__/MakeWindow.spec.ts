// SPDX-License-Identifier: Apache-2.0

import { mount, type VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";

import MakeWindow from "@/components/MakeWindow.vue";

let window: VueWrapper;
beforeEach(() => {
  window = mount(MakeWindow, {
    props: { title: "Add a machine", name: "web01", act: "Add machine" },
    slots: { default: `<input id="name" autofocus /><input id="mac" />`, picture: "<i></i>" },
    attachTo: document.body,
  });
});
const focused = (): string | undefined => document.activeElement?.id || document.activeElement?.textContent?.trim();
const refused = async (props: object = {}): Promise<void> => {
  await window.setProps({ busy: true, error: "" });
  await window.setProps({ busy: false, ...props });
  await nextTick();
};

describe("a window that makes something", () => {
  it("begins at its first field, and is sent from any of them", async () => {
    expect(focused()).toBe("name");
    await window.get("form").trigger("submit");
    expect(window.emitted("act")).toHaveLength(1);
    await window.setProps({ busy: true });
    expect(window.findAll("footer button").map((one) => one.attributes("disabled"))).toEqual(["", ""]);
  });

  it("goes to the first field that something is wrong with", async () => {
    window.get("#mac").element.setAttribute("aria-invalid", "true");
    await refused();
    expect(focused()).toBe("mac");
  });

  it("goes to what is said over the fields, which may be out of sight", async () => {
    window.get("#mac").element.setAttribute("aria-invalid", "true");
    await refused({ error: "The server can’t be reached." });
    expect(focused()).toBe("The server can’t be reached.");
  });

  it("has another button in place of Cancel where that does more than to close it", () => {
    const sends = mount(MakeWindow, {
      props: { title: "Upload an image", name: "Debian 13", act: "Get it" },
      slots: { cancel: "<button type='button'>Stop sending it</button>" },
    });
    expect(sends.findAll("footer button").map((one) => one.text())).toEqual(["Stop sending it", "Get it"]);
  });

  it("stays where it is when nothing is wrong", async () => {
    window.get<HTMLInputElement>("#mac").element.focus();
    await refused();
    expect(focused()).toBe("mac");
  });
});
