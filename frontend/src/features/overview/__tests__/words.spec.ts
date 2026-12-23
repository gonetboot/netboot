// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import type { GroupInShort } from "@/features/overview/api";
import { asked, lastly, others, since } from "@/features/overview/words";

const NOW = new Date(2000, 11, 23, 14, 32);
const before = (minutes: number): Date => new Date(NOW.getTime() - minutes * 60_000);
const plain = (words: string): string => words.replaceAll("\u00a0", " ");
const TIME = String.raw`(2:06 PM|14:06)`;

describe("a machine that needs somebody", () => {
  const at = before(26).toISOString();

  it("has done so since its install went wrong", () => {
    expect(plain(since(machineOf("ceph04", "stopped", { at }), NOW))).toMatch(new RegExp(`^It stopped at ${TIME}\\.$`));
    const silent = machineOf("web06", "silent", { at, last_install: "Ubuntu 24.04" });
    expect(plain(since(silent, NOW))).toMatch(new RegExp(`^It began installing Ubuntu 24.04 at ${TIME}\\.$`));
    const early = machineOf("web07", "silent", { at, reason: "It has not asked for its answer file." });
    expect(plain(since(early, NOW))).toMatch(new RegExp(`^It got its boot script at ${TIME}\\.$`));
    expect(since(machineOf("bench01", "cannot_boot", { at }), NOW), "that is none of an install").toBe("");
  });

  it("goes with how the others in its group did, where nothing else went wrong", () => {
    const group = (count: number, installed: number): GroupInShort => ({
      ...{ id: 3, name: "Storage", boot_entry: null, paused: false },
      ...{ count, installed, machines: [] },
    });
    expect(others(group(5, 4))).toBe("The other 4 in Storage installed fine.");
    expect(others(group(2, 1))).toBe("The other one in Storage installed fine.");
    expect(others(group(5, 3)), "another of them has not").toBe("");
    expect(others(group(1, 0)), "there is no other").toBe("");
  });
});

describe("on a quiet day", () => {
  it("is said what installed last, and when", () => {
    const last = (at: Date): string =>
      plain(lastly(machineOf("ceph05", "installed", { installed_at: at.toISOString() }), NOW));
    expect(last(before(26))).toMatch(
      new RegExp(`^Nothing is installing\\. The last one, ceph05, finished at ${TIME}\\.$`),
    );
    expect(last(before(24 * 60))).toBe("Nothing is installing. The last one, ceph05, finished yesterday.");
    expect(last(before(6 * 24 * 60))).toBe("Nothing is installing. The last one, ceph05, finished on December 17.");
  });
});

describe("a machine that nobody knows", () => {
  it("has asked so many times, and that long ago", () => {
    expect(plain(asked(1, before(6), NOW))).toBe("Once, 6 min ago");
    expect(plain(asked(1200, before(0), NOW))).toBe("1,200 times, just now");
  });
});
