// SPDX-License-Identifier: Apache-2.0

import { expect, it } from "vitest";

import { card, inFull, WEB01 } from "@/features/machines/__tests__/fleet";
import type { Card } from "@/features/machines/api";
import { draftOf, mergeCards, without, type CardDraft } from "@/features/machines/draft";

const ENO1 = card({ name: "eno1" });
const ENO2 = card({ name: "eno2", primary: false });
const ENO3 = card({ name: "eno3", primary: false });
const cardsOf = (...interfaces: Card[]): CardDraft[] => draftOf(inFull(WEB01, { interfaces })).interfaces;
const says = (cards: CardDraft[]): string[] =>
  cards.map(({ name, primary }) => (primary ? `${name}, the primary one` : name));

it("the interfaces that two people change have one primary one, whatever each of them made of that", () => {
  const was = cardsOf(ENO1, ENO2, ENO3);
  const theirs = cardsOf({ ...ENO1, primary: false }, ENO2, { ...ENO3, primary: true });
  expect(says(mergeCards(was, was, theirs)), "as it is saved").toEqual(["eno1", "eno2", "eno3, the primary one"]);
  const withoutFirst = without(was, was[0]!.key);
  expect(says(mergeCards(was, withoutFirst, theirs)), "as it is here").toEqual(["eno2, the primary one", "eno3"]);
  const withoutThird = without(was, was[2]!.key);
  expect(says(mergeCards(was, withoutThird, theirs)), "the first, once that is gone").toEqual([
    "eno1, the primary one",
    "eno2",
  ]);
});

it("an interface that somebody else adds is another one, though one here is called that by now", () => {
  const was = cardsOf(ENO1);
  const here = was.map((one) => ({ ...one, name: "lan0" }));
  const both = mergeCards(was, here, cardsOf(ENO1, { ...ENO2, name: "lan0" }));
  expect(says(both), "which the server does not take").toEqual(["lan0, the primary one", "lan0"]);
  expect(new Set(both.map(({ key }) => key)).size).toBe(2);
});
