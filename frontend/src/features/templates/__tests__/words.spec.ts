// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { formatName, forWhom, readBy, writtenIn } from "@/content/formats";
import { byTemplate, KEYS, snippetOf } from "@/features/templates/__tests__/files";
import {
  formatsOf,
  included,
  includedBy,
  includesIn,
  lineOf,
  paintedAs,
  usedBy,
  uses,
  usesFor,
  whereOf,
  whoIncludes,
} from "@/features/templates/words";

describe("who a file is for", () => {
  it("is said by its format, and by its system where that says nothing", () => {
    expect(readBy("preseed", "debian")).toBe("Preseed, for Debian");
    expect(readBy("other", "proxmox")).toBe("For Proxmox VE’s installer");
    expect([forWhom("cloud-init", "ubuntu"), forWhom("other", "alpine"), forWhom("other", "")]).toEqual([
      "For Ubuntu’s server installer",
      "For Alpine, run from memory",
      "Plain text",
    ]);
  });

  it("is what somebody chooses a format by, and a snippet can be for all of them", () => {
    expect(formatsOf("template").map(({ name }) => name)).toEqual([
      "Preseed",
      "Kickstart",
      "Cloud-init",
      "AutoYaST",
      "unattend.xml",
      "Ignition",
      "Other",
    ]);
    expect(formatsOf("snippet")[0]).toEqual({ value: "any", name: formatName("any") });
  });

  it("decides what it is written in", () => {
    expect([writtenIn("autoyast"), writtenIn("other"), writtenIn("any")]).toEqual([
      "AutoYaST with Jinja",
      "Plain text with Jinja",
      "Shell with Jinja",
    ]);
  });

  it("decides its colours, but for a script that Windows runs", () => {
    expect(paintedAs("snippet", "unattend", "wpeinit\r\n")).toBe("any");
    expect(paintedAs("snippet", "unattend", "\n  <Path/>")).toBe("unattend");
    expect(paintedAs("template", "unattend", "wpeinit")).toBe("unattend");
  });
});

describe("who uses a file", () => {
  const entries = (n: number): { id: number; name: string; icon: string }[] =>
    Array.from({ length: n }, (_, id) => ({ id, name: `Debian ${13 - id}`, icon: "debian" }));

  it("is said by name, and by number where there are many", () => {
    expect([0, 1, 2, 6].map((n) => uses({ boot_entries: entries(n), groups: [], machines: [] }))).toEqual([
      "Nothing uses it yet",
      "Debian 13 uses it",
      "Debian 13 and Debian 12 use it",
      "Debian 13, Debian 12, Debian 11 and 3 more use it",
    ]);
    const web = [{ id: 1, name: "Web servers" }];
    const web01 = [{ id: 1, name: "web01" }];
    expect(uses({ boot_entries: entries(1), groups: web, machines: web01 })).toBe(
      "Debian 13, Web servers and web01 use it",
    );
    expect(uses({ boot_entries: [], groups: [], machines: web01 })).toBe("web01 uses it");
    const all = usedBy({ boot_entries: entries(1), groups: web, machines: web01 });
    expect(all.map(({ kind, name, system }) => [kind, name, system])).toEqual([
      ["boot_entry", "Debian 13", "debian"],
      ["group", "Web servers", ""],
      ["machine", "web01", ""],
    ]);
  });

  it("is said with the machines that get it, but for those that have been named already", () => {
    const machines = (...names: string[]): { id: number; name: string }[] => names.map((name, id) => ({ id, name }));
    const it = { boot_entries: entries(1), groups: [], machines: [] };
    expect(usesFor({ ...it, written_for: machines("web01", "web02") })).toBe("Debian 13 uses it, for web01 and web02");
    expect(usesFor({ ...it, written_for: [] })).toBe("Debian 13 uses it");
    expect(usesFor({ ...it, machines: machines("web01"), written_for: machines("web01") })).toBe(
      "Debian 13 and web01 use it",
    );
  });

  it("is counted for a snippet, which many kinds of things can include", () => {
    const by = [byTemplate(1, "a"), { ...byTemplate(1, "b"), kind: "boot_entry" as const }, byTemplate(2, "c")];
    expect(whoIncludes(by)).toBe("2 templates and 1 boot entry");
    expect([included(KEYS), included(snippetOf(1, "a")), included(snippetOf(1, "a", { for_windows: true }))]).toEqual([
      "1 template includes it",
      "Nothing includes it yet",
      "Windows PE runs it once it has started",
    ]);
  });

  it("is read from its text, by any of the names that a snippet is found by", () => {
    const text = [
      "text",
      "{% include \"ssh-authorized-keys\" %} {%- include 'Find disk' -%}",
      '{%+ include "ssh authorized keys" %}',
      '{% include name %} {# include "x" #}',
    ];
    expect([...includesIn(text.join("\n"))]).toEqual([
      ["ssh-authorized-keys", 2],
      ["find-disk", 2],
    ]);
  });
});

describe("the line that includes a snippet", () => {
  it("is known by what it includes, if it is nothing but that", () => {
    expect(includedBy(lineOf("ssh-keys"))).toBe("ssh-keys");
    expect(includedBy("  {%- include 'ssh-keys' -%} ")).toBe("ssh-keys");
    expect([includedBy("sh -c '{% include \"x\" %}'"), includedBy("systemctl restart sshd"), includedBy("")]).toEqual([
      "",
      "",
      "",
    ]);
  });
});

describe("when something in a file holds", () => {
  it.each([
    ["if", "windows_admin_password", "Only with `windows_admin_password`"],
    ["if", "not primary.name", "Only without `primary.name`"],
    ["elif", "gateway", "Otherwise with `gateway`"],
    ["else", "gateway", "Only without `gateway`"],
    ["else", "not gateway", "Only with `gateway`"],
    ["if", 'firmware == "uefi"', "Only where `firmware` is “uefi”"],
    ["if", "firmware != 'uefi'", "Only where `firmware` is not “uefi”"],
    ["else", 'firmware == "uefi"', "Only where `firmware` is not “uefi”"],
    ["else", 'firmware != "uefi"', "Only where `firmware` is “uefi”"],
    ["if", "a and b", "Only where `a and b`"],
    ["elif", "a and b", "Otherwise where `a and b`"],
    ["else", "a and b", "Where this does not hold: `a and b`"],
    ["for", "disk in disks", "For each `disk in disks`"],
  ] as const)("is said in plain words: %s %s", (word, says, words) => {
    expect(whereOf({ word, says, line: 1 })).toBe(words);
  });
});
