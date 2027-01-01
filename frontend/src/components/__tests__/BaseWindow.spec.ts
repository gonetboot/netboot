// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import BaseWindow from "@/components/BaseWindow.vue";

const open = (body = "<p>The body.</p>", foot?: string): VueWrapper =>
  mount(BaseWindow, {
    props: { title: "Add a machine", lead: "It can be changed later." },
    slots: foot ? { default: body, foot } : { default: body },
    attachTo: document.body,
  });

describe("a window", () => {
  it("is named by its title, and has a foot only where it was given one", () => {
    const plain = open();
    const id = plain.get("dialog").attributes("aria-labelledby");
    expect(plain.get(`#${id}`).text()).toBe("Add a machine");
    expect(plain.get("header p").text()).toBe("It can be changed later.");
    expect(plain.find("footer").exists()).toBe(false);
    expect(open(undefined, "<button>Add</button>").get("footer").text()).toBe("Add");
  });

  it("begins at what asks for it, or else at itself", () => {
    const itself = open();
    expect(document.activeElement).toBe(itself.get("dialog").element);
    itself.unmount();
    const field = open("<input id='name' autofocus />");
    expect(document.activeElement).toBe(field.get("#name").element);
  });

  it("asks to be closed by the cross, by Escape, and by a press beside it", async () => {
    const window = open();
    await window.get(".nb-close").trigger("click");
    await window.get("dialog").trigger("cancel");
    await window.get("dialog").trigger("mousedown");
    await window.get("dialog").trigger("click");
    expect(window.emitted("close")).toHaveLength(3);
  });

  it("does not take it for a press beside it when somebody selects words and lets go there", async () => {
    const window = open();
    await window.get("p").trigger("mousedown");
    await window.get("dialog").trigger("click");
    await window.get("dialog").trigger("mousedown");
    await window.get("p").trigger("click");
    expect(window.emitted("close")).toBeUndefined();
  });

  it("stays while it has to, and comes back when the browser closes it all the same", async () => {
    const window = open();
    await window.setProps({ stay: true });
    await window.get("dialog").trigger("cancel");
    await window.get("dialog").trigger("mousedown");
    await window.get("dialog").trigger("click");
    const dialog = window.get("dialog").element as HTMLDialogElement;
    dialog.close(); // as browsers do when Escape is pressed often enough
    await flushPromises();
    expect(dialog.open).toBe(true);
    expect(window.emitted("close")).toBeUndefined();
    await window.get(".nb-close").trigger("click");
    expect(window.emitted("close")).toHaveLength(1);
    await window.setProps({ stay: false });
    dialog.close();
    await flushPromises();
    expect(window.emitted("close")).toHaveLength(2);
  });

  it("is closed when it goes, which has the browser give the keyboard back", () => {
    const window = open();
    const dialog = window.get("dialog").element as HTMLDialogElement;
    window.unmount();
    expect(dialog.open).toBe(false);
  });
});
