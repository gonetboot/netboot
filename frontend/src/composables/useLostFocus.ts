// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose } from "vue";

// useLostFocus has the keyboard go on from the page once what had it is gone: the button of a row that was deleted, say, or
// one in the window that asked first. A browser leaves it nowhere then, and whoever has the page read out begins at the
// very top. While a window is open, it goes to that. A part of a page that knows a better place puts it there itself.
export function useLostFocus(): void {
  let had: HTMLElement | null = null;
  const came = ({ target }: FocusEvent): void => void (had = target as HTMLElement);

  const changes = new MutationObserver(() => {
    if (!had || had.isConnected || document.activeElement !== document.body) return;
    had = null;
    const open = [...document.querySelectorAll<HTMLElement>("dialog[open]")].at(-1);
    (open ?? document.getElementById("main"))?.focus({ preventScroll: true });
  });

  document.addEventListener("focusin", came);
  changes.observe(document.body, { childList: true, subtree: true });
  onScopeDispose(() => {
    document.removeEventListener("focusin", came);
    changes.disconnect();
  });
}
