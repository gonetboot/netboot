// SPDX-License-Identifier: Apache-2.0

export interface Changed {
  count: number; // how many lines somebody would say they have changed
  lines: number[]; // which ones are new or different now, counted from 1
}

// Hunk is a place where two texts are not the same: the lines that one has there, and those of the other. Where one has
// none, it is the line that the others would come before.
export interface Hunk {
  before: number; // the first of them in the one text, counted from 1
  after: number; // and in the other
  gone: string[];
  come: string[];
}

const MOST = 1_000; // lines that went or came between the first change and the last. With more all of it counts as changed.

// changedLines compares a text with what it was.
export function changedLines(before: string, after: string): Changed {
  let count = 0;
  const lines: number[] = [];
  for (const { after: first, gone, come } of hunks(before, after)) {
    count += Math.max(gone.length, come.length); // a line in place of another is one, not two
    for (let i = 0; i < come.length; i++) lines.push(first + i);
  }
  return { count, lines };
}

// hunks is all the places where two texts are not the same.
export function hunks(before: string, after: string): Hunk[] {
  if (before === after) return [];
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
  const all: Hunk[] = [];
  let i = 0;
  let j = 0;
  while (i < gone.length || j < come.length) {
    const start = [i, j] as const;
    while (i < gone.length && !kept.has(i)) i++;
    j = i < gone.length ? kept.get(i)! : come.length;
    all.push({
      before: from + start[0] + 1,
      after: from + start[1] + 1,
      gone: gone.slice(start[0], i),
      come: come.slice(start[1], j),
    });
    while (i < gone.length && kept.get(i) === j) {
      i++;
      j++;
    }
  }
  return all;
}

// moved is where some lines are in a text in which something has changed since. What is new right after them is not theirs.
export function moved<L extends { from: number; to: number }>(lines: L, since: Hunk[]): L {
  const by = (line: number): number =>
    since.reduce((n, { before, gone, come }) => (before <= line ? n + come.length - gone.length : n), 0);
  return { ...lines, from: lines.from + by(lines.from - 1), to: lines.to + by(lines.to) };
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
