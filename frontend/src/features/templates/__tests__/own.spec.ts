// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import type { Own } from "@/features/templates/api";
import { otherwiseIn, readOwn, writeOwn } from "@/features/templates/own";

const ZONE: Own = {
  variable: "timezone",
  before: '{{ timezone | default("',
  otherwise: "UTC",
  after: '") }}',
  alone: false,
};
const PASSWORD: Own = {
  variable: "root_password_crypted",
  before: "{{ root_password_crypted }}",
  otherwise: "",
  after: "",
  alone: true,
};
// What is made of a name by more than its default stands between other words.
const URL: Own = {
  variable: "repo_url",
  before: '{{ repo_url if repo_url else "',
  otherwise: "https://example.com",
  after: '" }}',
  alone: false,
};

describe("a value that each machine can have its own of", () => {
  it.each([
    [ZONE, '{{ timezone | default("UTC") }}', { own: true, others: "UTC" }],
    [ZONE, '{{ timezone | default("") }}', { own: true, others: "" }],
    [ZONE, "{{timezone|default('Asia/Tokyo')}}", { own: true, others: "Asia/Tokyo" }],
    [ZONE, '{{- timezone | default("UTC", true) -}}', { own: true, others: "UTC" }],
    [ZONE, "{{ timezone }}", { own: true, others: "" }],
    [ZONE, '{{ timezone | default("a \\"b\\" \\\\") }}', { own: true, others: 'a "b" \\' }],
    [ZONE, "UTC", { own: false, others: "UTC" }],
    [
      ZONE,
      '{{ windows_timezone | default("UTC") }}',
      { own: false, others: '{{ windows_timezone | default("UTC") }}' },
    ],
    [ZONE, '{{ timezone | default("a") }} {{ x | default("b") }}', "it is more than that"],
    [PASSWORD, "{{ root_password_crypted }}", { own: true, others: "" }],
    [PASSWORD, "{{root_password_crypted}}", { own: true, others: "" }],
    [PASSWORD, "$6$x", { own: false, others: "$6$x" }],
    [URL, '{{ repo_url if repo_url else "https://a" }}', { own: true, others: "https://a" }],
    [URL, "{{ repo_url if repo_url else 'https://a' }}", "nobody else writes it like that"],
  ])("is taken apart: %#", (own, text, says) => {
    expect(readOwn(own, text)).toEqual(typeof says === "string" ? { own: false, others: text } : says);
  });

  it("is written as it is read", () => {
    for (const [own, others] of [
      [ZONE, 'a "b" \\ c'],
      [URL, "https://b"],
      [PASSWORD, ""],
    ] as const) {
      expect(readOwn(own, writeOwn(own, { own: true, others }))).toEqual({ own: true, others });
      expect(writeOwn(own, { own: false, others: "for all" })).toBe("for all");
    }
    expect(writeOwn(PASSWORD, { own: true, others: "nobody gets this" })).toBe("{{ root_password_crypted }}");
  });
});

describe("what a file gives a machine that has none", () => {
  it.each([
    ['a {{ hostname }}\nb {{ timezone | default("UTC") }}\nc {{ timezone | default("x") }}', "timezone", "UTC"],
    ["{{ timezone|lower|default('say \\'utc\\'') }}", "timezone", "say 'utc'"],
    ['{{ timezone | default("") }}', "timezone", ""],
    ['{{ primary.name if primary.name else "eth0" }}', "primary.name", "eth0"],
    ["{{ timezone }}", "timezone", undefined],
    ['{{ windows_timezone | default("UTC") }}', "timezone", undefined],
    ['{{ primaryXname | default("eth0") }}', "primary.name", undefined],
  ])("is the first thing that it says about it: %#", (text, variable, others) => {
    expect(otherwiseIn(text, variable)).toBe(others);
  });
});
