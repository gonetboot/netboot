// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose, shallowRef, watch, type ShallowRef } from "vue";

const SOON_MS = 1_000;
const PRESSABLE = "a, button, label, input, select";

// useStill is what a page shows of something that changes by itself. A change that moves things about on it (shape) waits
// while somebody is about to press one of them, which is until a second after the pointer moved over it, or the keyboard
// came to it. What somebody has done themselves they are to see at once (atOnce).
export function useStill<T>(
  value: () => T,
  shape: (of: T) => unknown,
): { shown: Readonly<ShallowRef<T>>; atOnce: () => void } {
  const shown = shallowRef(value());
  let aimedAt = 0;
  let own = false;
  let timer = 0;

  function follow(): void {
    window.clearTimeout(timer);
    const wait = own || shape(value()) === shape(shown.value) ? 0 : aimedAt + SOON_MS - Date.now();
    if (wait > 0) {
      timer = window.setTimeout(follow, wait);
      return;
    }
    shown.value = value();
    own = false;
  }
  watch(value, follow);

  function aim({ target }: Event): void {
    if (target instanceof Element && target.closest(PRESSABLE)) aimedAt = Date.now();
  }
  const signs = ["pointermove", "pointerdown", "focusin"];
  for (const sign of signs) document.addEventListener(sign, aim);
  onScopeDispose(() => {
    window.clearTimeout(timer);
    for (const sign of signs) document.removeEventListener(sign, aim);
  });

  return { shown, atOnce: () => (own = true) };
}
