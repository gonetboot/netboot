// SPDX-License-Identifier: Apache-2.0

import type { Plugin } from "vue";

// Whoever presses a button, a link or a box has the keyboard there from then on. A window gives it back to where it was,
// and a part of a page that changes keeps it. Safari alone leaves it out, and with it every browser on an iPhone. So it
// is put there before anything else hears of the press, and without the ring that is for those who came with a key.
//
// Only a press with a mouse or a finger counts, which has a detail. A browser also says that the button of a form was
// pressed when somebody presses Enter in one of its fields, and they are to stay there.
export const focusPressed: Plugin = {
  install(): void {
    document.addEventListener(
      "click",
      ({ target, detail }) => {
        const near = (target as Element).closest<HTMLElement>("button, a[href], input, label");
        const pressed = near instanceof HTMLLabelElement ? near.control : near;
        if (detail && pressed !== document.activeElement) pressed?.focus({ preventScroll: true, focusVisible: false });
      },
      { capture: true },
    );
  },
};
