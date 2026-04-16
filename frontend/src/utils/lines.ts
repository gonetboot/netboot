// SPDX-License-Identifier: Apache-2.0

export interface Changed {
  count: number; // how many lines somebody would say they have changed
  lines: number[]; // which ones are new or different now, counted from 1
}

const MOST = 1_000; // lines that went or came between the first change and the last. With more all of it counts as changed.

// changedLines compares a text with what it was.
export function changedLines(before: string, after: string): Changed {
  if (before === after) return { count: 0, lines: [] };
  const old = before.split("\n");
  const now = after.split("\n");

  // Mostly somebody changes one place, and all before and after it is the same.
  let from = 0;
  while (from < old.length && from < now.length && old[from] === now[from]) from++;
  let same = 0;
  while (same < Math.min(old.length, now.length) - from && old.at(-1 - same) === now.at(-1 - same)) same++;
  const gone = old.slice(from, old.length - same);
  const come = now.slice(from, now.length - same);

  const kept = stayed(gone, come);
  const lines: number[] = [];
  let count = 0;
  let i = 0;
  let j = 0;
  while (i < gone.length || j < come.length) {
    const start = [i, j] as const;
    while (i < gone.length && !kept.has(i)) i++;
    const next = i < gone.length ? kept.get(i)! : come.length;
    for (; j < next; j++) lines.push(from + j + 1);
    count += Math.max(i - start[0], j - start[1]); // a line in place of another is one, not two
    while (i < gone.length && kept.get(i) === j) {
      i++;
      j++;
    }
  }
  return { count, lines };
}

// stayed is as many lines as both have in the same order: where each of the first is in the second. It takes a step for
// each line that went or came (Myers, "An O(ND) Difference Algorithm"), so a long text in which little was changed is
// quick. Of several ways that are as short it takes one on which a line and what came in its place are together.
function stayed(first: string[], second: string[]): Map<number, number> {
  const found = new Map<number, number>();
  if (!first.length || !second.length) return found;
  const same = (i: number, j: number): boolean => i >= 0 && i < first.length && first[i] === second[j];

  const middle = MOST + 1;
  // How far into the first one gets, by how much further that is than into the second (k). -2 is nowhere, and so is -1.
  const got = new Int32Array(2 * middle + 1).fill(-2);
  got[middle + 1] = 0;
  const before: Int32Array[] = []; // each step, as much of got as that goes on from
  for (let step = 0; step <= MOST; step++) {
    before.push(got.slice(middle - step - 1, middle + step + 2));
    for (let k = -step; k <= step; k += 2) {
      const went = got[middle + k - 1]! + 1;
      const came = got[middle + k + 1]!;
      let i = Math.min(went, came);
      while (same(i, i - k)) i++;
      i = Math.max(i, went, came);
      while (same(i, i - k)) i++;
      got[middle + k] = i;
      if (i >= first.length && i - k >= second.length) return back(i, i - k);
    }
  }
  return found;

  // back goes the same way from its end, and notes what stayed.
  function back(i: number, j: number): Map<number, number> {
    for (const had of before.reverse()) {
      const k = i - j;
      const at = (had.length - 1) / 2 + k;
      const went = had[at - 1]! + 1;
      const came = had[at + 1]!;
      const near = Math.min(went, came);
      let start = i;
      while (start > near && same(start - 1, start - 1 - k)) start--;
      if (start > near) start = Math.max(went, came);
      for (; i > start; i--) found.set(i - 1, i - 1 - k);
      const cameLast = start === came && (start !== went || k < 0);
      [i, j] = cameLast ? [start, start - k - 1] : [start - 1, start - k];
    }
    return found;
  }
}
