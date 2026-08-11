// SPDX-License-Identifier: Apache-2.0

import { onBeforeUpdate, onUpdated } from "vue";

// useKeptFocus keeps the keyboard in a part of a page (within) where a button can be gone once it has done what it says.
// It goes to what has come in the place of that button, and not to the page as a whole, where useLostFocus has it go.
export function useKeptFocus(within: () => HTMLElement | null, place: () => HTMLElement | null | undefined): void {
  let had = false;
  onBeforeUpdate(() => (had = !!within()?.contains(document.activeElement)));
  onUpdated(() => {
    if (had && document.activeElement === document.body) place()?.focus();
  });
}
