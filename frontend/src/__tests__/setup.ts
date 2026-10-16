// SPDX-License-Identifier: Apache-2.0

import { enableAutoUnmount } from "@vue/test-utils";
import { createPinia, disposePinia, setActivePinia, type Pinia } from "pinia";
import { afterEach, beforeEach } from "vitest";

import { forgetAddresses } from "@/utils/pages";

// Every test has stores of its own, as every visit does, and leaves nothing on the page.
let pinia: Pinia;
beforeEach(() => {
  pinia = createPinia();
  setActivePinia(pinia);
  forgetAddresses();
});
afterEach(() => disposePinia(pinia));
enableAutoUnmount(afterEach);

// There is no screen here to say whether the system has it dark. It has it light, and a test about that says so itself.
window.matchMedia = (query: string): MediaQueryList =>
  ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  }) as MediaQueryList;
window.scrollTo = () => undefined;
Element.prototype.scrollIntoView = () => undefined;

// It has windows, and does not know how one opens, nor that the keyboard goes back to where it was.
const before = new WeakMap<HTMLDialogElement, Element | null>();
HTMLDialogElement.prototype.showModal = function () {
  before.set(this, document.activeElement);
  this.setAttribute("open", "");
  this.querySelector<HTMLElement>("[autofocus]")?.focus();
};
HTMLDialogElement.prototype.close = function () {
  if (!this.open) return;
  this.removeAttribute("open");
  (before.get(this) as HTMLElement | null | undefined)?.focus();
  // A browser says so a moment later, when what drew the window may be gone already.
  queueMicrotask(() => this.dispatchEvent(new Event("close")));
};
