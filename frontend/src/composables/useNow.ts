// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose, shallowRef, type ShallowRef } from "vue";

const EVERY_MS = 20_000;

// useNow is the time, for a page that says how long ago something was. It goes on by itself while the page is open.
export function useNow(): Readonly<ShallowRef<Date>> {
  const now = shallowRef(new Date());
  const timer = window.setInterval(() => (now.value = new Date()), EVERY_MS);
  onScopeDispose(() => window.clearInterval(timer));
  return now;
}
