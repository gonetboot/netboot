// SPDX-License-Identifier: Apache-2.0

// Row is one of those that somebody writes in, with a name and something to it. A page tells them apart by the key.
export interface Row {
  key: number;
  name: string;
}

// inPlace has rows say what there is now, and leaves each where it is, so that nobody loses the one they are writing in. What
// is new comes where it stands among the others. Those that are on the page only (own) stay as they are.
export function inPlace<R extends Row>(rows: R[], now: R[], own: (row: R) => boolean): R[] {
  const next = rows.filter((row) => own(row) || now.some(({ name }) => name === row.name.trim()));
  let at = 0;
  for (const one of now) {
    // Of two with the same name the last one counts.
    const there = next.findLastIndex((row) => !own(row) && row.name.trim() === one.name);
    if (there < 0) next.splice(at++, 0, one);
    else {
      Object.assign(next[there]!, one, { key: next[there]!.key });
      at = there + 1;
    }
  }
  return next;
}
