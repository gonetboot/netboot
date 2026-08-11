// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose } from "vue";

// useLostFocus has the keyboard go on from the page once what had it is gone: the button of a row that was deleted, say, or
// one in the window that asked first. A browser leaves it nowhere then, and whoever has the page read out begins at the
// very top. While a window is open, it goes to that. A part of a page that knows a better place puts it there itself.
//
// A browser also takes it from a button that cannot be pressed for as long as it is at work. That has it back afterwards.
export function useLostFocus(): void {
  let had: HTMLElement | null = null;
  let taken = false;
  const came = ({ target }: FocusEvent): void => void (had = target as HTMLElement);
  const left = ({ target }: FocusEvent): void => void (taken = (target as HTMLElement).matches(":disabled"));

  const changes = new MutationObserver(() => {
    if (!had || document.activeElement !== document.body) return;
    if (had.isConnected) {
      if (taken && !had.matches(":disabled")) had.focus({ preventScroll: true });
      return;
    }
    had = null;
    const open = [...document.querySelectorAll<HTMLElement>("dialog[open]")].at(-1);
    (open ?? document.getElementById("main"))?.focus({ preventScroll: true });
  });

  document.addEventListener("focusin", came);
  document.addEventListener("focusout", left);
  changes.observe(document.body, { attributeFilter: ["disabled"], childList: true, subtree: true });
  onScopeDispose(() => {
    document.removeEventListener("focusin", came);
    document.removeEventListener("focusout", left);
    changes.disconnect();
  });
}
