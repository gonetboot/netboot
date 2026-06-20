// SPDX-License-Identifier: Apache-2.0

import { beforeEach, describe, expect, it } from "vitest";
import { createApp } from "vue";

import { focusPressed } from "@/plugins/focusPressed";

createApp({}).use(focusPressed); // once, as the listener is there for as long as the page

// press is what a browser says of a press that leaves the keyboard where it was, as Safari does. A key has no detail.
function press(what: string, detail = 1): string | undefined {
  document.querySelector(what)!.dispatchEvent(new MouseEvent("click", { bubbles: true, detail }));
  return document.activeElement?.id;
}

beforeEach(() => {
  document.body.innerHTML = `
    <form onsubmit="return false">
      <input id="name" />
      <button id="save"><b>Save</b></button>
      <a id="back" href="#back">Back</a>
      <label id="words"><input id="box" type="checkbox" /><span>Keep it</span></label>
      <label id="for-nothing">Nothing</label>
      <p>Nothing to press</p>
    </form>`;
});

describe("the keyboard", () => {
  it("goes to what is pressed, and to the box that some words belong to", () => {
    expect([press("#save b"), press("#back"), press("#words span"), press("#name")]).toEqual([
      "save",
      "back",
      "box",
      "name",
    ]);
  });

  it("stays where it is when what is pressed is nothing that could have it", () => {
    document.getElementById("name")!.focus();
    expect([press("p"), press("#for-nothing")]).toEqual(["name", "name"]);
  });

  it("stays in a field where somebody presses Enter, which a browser says is a press of the form's button", () => {
    document.getElementById("name")!.focus();
    expect(press("#save", 0)).toBe("name");
  });
});
