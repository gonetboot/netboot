// SPDX-License-Identifier: Apache-2.0

import { createPinia, setActivePinia } from "pinia";
import { beforeEach } from "vitest";

// Every test has stores of its own, as every visit does.
beforeEach(() => {
  setActivePinia(createPinia());
});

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
