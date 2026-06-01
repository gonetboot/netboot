// SPDX-License-Identifier: Apache-2.0

// How the tiles of the overview lie beside each other. What is on it differs from one day to the next and from one Netboot
// to another, so the rows are worked out: each of them is full, and no tile is much wider than what is in it needs. The
// styles choose between three such layouts by the room there is, and on a phone the tiles are one under the other.

export interface Wish {
  wide: number; // so many of twelve columns
  alone?: boolean; // in a row of its own where only two tiles fit beside each other
  pictures?: number; // of machines that are in it
}

const COLUMNS = 12;

// ROOM is how many pictures there are at most in a tile. The last place says how many more there are, if there are more.
export const ROOM = 12;

// layout is the variables of each tile: how many columns it has, and how many of its pictures stand beside each other.
export function layout(wishes: Wish[]): Record<string, number>[] {
  const wide = inRows(wishes.map((wish) => wish.wide));
  // The same with less room: there each column holds less, so everything needs more of them.
  const middle = inRows(wishes.map((wish) => Math.min(COLUMNS, Math.ceil(wish.wide * 1.25))));
  const narrow = inPairs(wishes.map((wish) => !!wish.alone));
  return wishes.map(({ pictures = 0 }, i) => ({
    "--wide": wide[i]!,
    "--middle": middle[i]!,
    "--narrow": narrow[i]!,
    "--wide-n": abreast(pictures, wide[i]!),
    "--middle-n": abreast(pictures, Math.floor(middle[i]! * 0.85)),
    "--narrow-n": abreast(pictures, narrow[i] === COLUMNS ? 8 : 3),
  }));
}

// inRows ends the rows where the least is left over in all of them, and gives that to the tiles in the row.
export function inRows(wishes: number[]): number[] {
  // For each number of tiles from the first on, the best that can be done with those: how much is left over, each row
  // squared so that no single one has much, and the tile that the last row begins with.
  const best = [{ over: 0, from: 0 }];
  for (let to = 1; to <= wishes.length; to++) {
    let found = { over: Infinity, from: 0 };
    let room = COLUMNS;
    for (let from = to - 1; from >= 0 && (room -= wishes[from]!) >= 0; from--) {
      const over = best[from]!.over + room ** 2;
      if (over < found.over) found = { over, from };
    }
    best.push(found);
  }
  const rows: number[][] = [];
  for (let to = wishes.length; to > 0; to = best[to]!.from) rows.unshift(filled(wishes.slice(best[to]!.from, to)));
  return rows.flat();
}

// filled gives out what is left of a row, one column after another, to the tile that is stretched the least by it.
function filled(row: number[]): number[] {
  const given = [...row];
  const stretched = (i: number): number => (given[i]! + 1) / row[i]!;
  for (let left = COLUMNS - row.reduce((all, one) => all + one); left > 0; left--) {
    const least = row.reduce((found, _, i) => (stretched(i) < stretched(found) ? i : found), 0);
    given[least]!++;
  }
  return given;
}

// inPairs has two tiles beside each other but for those that stand alone. Where one is left over it does too.
function inPairs(alone: boolean[]): number[] {
  const last = alone.lastIndexOf(false);
  const odd = alone.filter((one) => !one).length % 2 === 1;
  return alone.map((one, i) => (one || (odd && i === last) ? COLUMNS : COLUMNS / 2));
}

// abreast is how many pictures stand beside each other where there is room for so many, with all rows about as long. One
// or two stand where they would in a row of three.
export function abreast(pictures: number, room: number): number {
  const rows = Math.ceil(pictures / room);
  return rows > 1 ? Math.ceil(pictures / rows) : Math.max(pictures, Math.min(3, room));
}
