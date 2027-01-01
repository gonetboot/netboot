// SPDX-License-Identifier: Apache-2.0

import { expect, it } from "vitest";

import { inPlace, type Row } from "@/utils/rows";

interface Given extends Row {
  value: string;
}
let made = 0;
const row = (name: string, value = ""): Given => ({ key: ++made, name, value });
const unnamed = ({ name }: Given): boolean => !name;
const said = (rows: Given[]): string[] => rows.map(({ name, value }) => `${name}=${value}`);

it("rows say what there is now, and stay the ones they were", () => {
  const [disk, packages] = [row("disk", "/dev/sda"), row("packages", "htop")];
  const now = inPlace([disk, packages], [row("packages", "vim"), row("disk", "/dev/sda")], unnamed);
  expect(said(now)).toEqual(["disk=/dev/sda", "packages=vim"]);
  expect(now.map(({ key }) => key)).toEqual([disk.key, packages.key]);
  expect(now[1]).toBe(packages);
});

it("a row that is new comes where it stands among the others, and one that is gone goes", () => {
  const [a, b, c] = [row("a"), row("b"), row("c")];
  expect(said(inPlace([a, c], [row("a"), row("b"), row("c")], unnamed)), "as after an undo").toEqual([
    "a=",
    "b=",
    "c=",
  ]);
  expect(said(inPlace([b], [row("a"), row("b"), row("c")], unnamed))).toEqual(["a=", "b=", "c="]);
  expect(said(inPlace([a, b, c], [row("b")], unnamed))).toEqual(["b="]);
  expect(said(inPlace([], [row("a"), row("b")], unnamed))).toEqual(["a=", "b="]);
});

it("a row that is on the page only stays where it is", () => {
  const [a, none, b] = [row("a"), row("", "half written"), row("b")];
  const now = inPlace([a, none, b], [row("a", "1"), row("b", "2"), row("c", "3")], unnamed);
  expect(said(now)).toEqual(["a=1", "=half written", "b=2", "c=3"]);
});

it("of two rows with the same name the last one counts, and both stay", () => {
  const now = inPlace([row("a", "1"), row("a", "2")], [row("a", "3")], unnamed);
  expect(said(now)).toEqual(["a=1", "a=3"]);
});

it("a row loses the spaces around its name once that is saved", () => {
  expect(said(inPlace([row(" a ", "1")], [row("a", "1")], unnamed))).toEqual(["a=1"]);
});
