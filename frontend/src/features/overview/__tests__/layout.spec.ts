// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { abreast, inRows, layout } from "@/features/overview/layout";

// rows takes the columns of all tiles apart again, where a row is full.
function rows(columns: number[]): number[][] {
  const all: number[][] = [[]];
  for (const one of columns) {
    if (all.at(-1)!.reduce((sum, wide) => sum + wide, 0) === 12) all.push([]);
    all.at(-1)!.push(one);
  }
  return all;
}

describe("the rows of the overview", () => {
  it("leaves tiles as wide as they would like to be where that fills the rows", () => {
    const day = [6, 3, 3, 4, 5, 3, 3, 2, 4, 3, 4, 8];
    expect(rows(inRows(day))).toEqual([
      [6, 3, 3],
      [4, 5, 3],
      [3, 2, 4, 3],
      [4, 8],
    ]);
  });

  it("shares what is left over in a row by how wide its tiles are", () => {
    expect(inRows([6, 3])).toEqual([8, 4]);
    expect(inRows([2, 9])).toEqual([2, 10]);
    expect(inRows([3])).toEqual([12]);
    expect(inRows([])).toEqual([]);
  });

  it("ends a row early rather than leave one tile alone in the next", () => {
    expect(rows(inRows([4, 4, 4, 2]))).toEqual([
      [6, 6],
      [8, 4],
    ]);
  });

  it("always fills every row, whatever there is", () => {
    // Every way of having up to five tiles, each from 2 to 12 wide.
    const ways = [[]] as number[][];
    for (const way of ways) if (way.length < 5) for (const wide of [2, 3, 4, 5, 6, 8, 12]) ways.push([...way, wide]);
    const wrong = ways.slice(1).filter((way) => {
      const got = inRows(way);
      const full = rows(got).every((row) => row.reduce((sum, wide) => sum + wide, 0) === 12);
      return !full || got.some((wide, i) => wide < way[i]!);
    });
    expect(ways).toHaveLength(19_608);
    expect(wrong).toEqual([]);
  });
});

describe("the pictures in a tile", () => {
  it("stand in rows that are about as long", () => {
    // How many there are, how many there is room for, and how many stand in each row.
    const all = [
      [1, 3, 3],
      [2, 4, 3],
      [2, 2, 2],
      [3, 3, 3],
      [4, 3, 2],
      [5, 3, 3],
      [6, 4, 3],
      [8, 5, 4],
      [8, 8, 8],
      [12, 8, 6],
      [12, 12, 12],
    ];
    for (const [pictures, room, row] of all) expect(abreast(pictures!, room!), `${pictures} in ${room}`).toBe(row);
  });

  it("are none in a tile without machines, which has columns like any other", () => {
    expect(abreast(0, 4)).toBe(3);
  });
});

describe("the layouts", () => {
  it("are one for each amount of room", () => {
    const [group, server, month] = layout([{ wide: 5, pictures: 8 }, { wide: 4 }, { wide: 3 }]);
    expect(group).toEqual({
      "--wide": 5,
      "--wide-n": 4,
      "--middle": 12, // where the other two have the next row
      "--middle-n": 8,
      "--narrow": 6,
      "--narrow-n": 3,
    });
    expect([server!["--wide"], server!["--middle"], server!["--narrow"]]).toEqual([4, 7, 6]);
    expect([month!["--wide"], month!["--middle"], month!["--narrow"]], "the one that is left over").toEqual([3, 5, 12]);
  });

  it("puts two tiles beside each other where there is not much, but for those that stand alone", () => {
    const narrow = (...alone: boolean[]): number[] =>
      layout(alone.map((one) => ({ wide: 4, alone: one }))).map((one) => one["--narrow"]!);
    expect(narrow(true, false, false)).toEqual([12, 6, 6]);
    expect(narrow(false, true, false)).toEqual([6, 12, 6]);
    expect(narrow(false, false, false, true)).toEqual([6, 6, 12, 12]);
    expect(narrow(true)).toEqual([12]);
  });
});
