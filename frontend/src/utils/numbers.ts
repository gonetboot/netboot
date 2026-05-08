// SPDX-License-Identifier: Apache-2.0

// numberIn is a number as somebody writes it, and 0 where nothing is written. Words are sent as a number that nothing can
// have, so that the server says so with all else that is wrong.
export function numberIn(written: string): number {
  const text = written.trim();
  if (!text) return 0;
  return /^\d{1,9}$/.test(text) ? Number(text) : -1;
}
