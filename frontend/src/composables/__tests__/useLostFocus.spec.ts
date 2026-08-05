// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { effectScope, nextTick, type EffectScope } from "vue";

import { useLostFocus } from "@/composables/useLostFocus";

const at = (id: string): HTMLElement => document.getElementById(id)!;
const now = (): string => document.activeElement!.id || document.activeElement!.tagName;

// gone takes something off the page, and says where the keyboard is then.
async function gone(id: string): Promise<string> {
  at(id).remove();
  await nextTick();
  return now();
}

let scope: EffectScope;
beforeEach(() => {
  document.body.innerHTML = `
    <main id="main" tabindex="-1">
      <ul>
        <li id="row"><button id="forget">Forget it</button></li>
        <li id="next"><button id="another">Forget it</button></li>
      </ul>
      <dialog id="window" tabindex="-1"><p id="asks"><button id="yes">Yes</button></p></dialog>
    </main>`;
  scope = effectScope();
  scope.run(useLostFocus);
});
afterEach(() => scope.stop());

describe("the keyboard", () => {
  it("goes on from the page once what had it is gone", async () => {
    at("forget").focus();
    expect(await gone("row")).toBe("main");
  });

  it("goes on from a window for as long as that is open", async () => {
    at("window").setAttribute("open", "");
    at("yes").focus();
    expect(await gone("asks")).toBe("window");
    expect(await gone("window")).toBe("main");
  });

  it("stays where it is when something else goes", async () => {
    at("another").focus();
    expect(await gone("row")).toBe("another");
  });

  it("is not brought to the page of whoever has left it alone", async () => {
    at("another").focus();
    at("another").blur();
    expect(await gone("row")).toBe("BODY");
  });

  it("goes back to a button that could not be pressed while it was at work", async () => {
    const button = at("forget") as HTMLButtonElement;
    button.focus();
    button.disabled = true;
    button.blur(); // as a browser does by itself
    await nextTick();
    expect(now(), "for as long as it is").toBe("BODY");
    button.disabled = false;
    await nextTick();
    expect(now()).toBe("forget");

    button.disabled = true;
    button.blur();
    at("another").focus();
    button.disabled = false;
    await nextTick();
    expect(now(), "unless they went on meanwhile").toBe("another");
  });

  it("is left alone once nobody looks after it", async () => {
    scope.stop();
    at("forget").focus();
    expect(await gone("row")).toBe("BODY");
  });
});
