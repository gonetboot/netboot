// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { paint } from "@/utils/paint";

const pieces = (line: string): string[] => paint(line).map(({ kind, words }) => `${kind}: ${words}`);

describe("a line of a script", () => {
  it("is cut into what it is made of, and nothing of it is lost", () => {
    const line = '  d-i passwd/username string "{{ user }}" and more';
    expect(
      paint(line)
        .map((one) => one.words)
        .join(""),
    ).toBe(line);
    expect(pieces('curl -H "Accept: text/plain" http://10.20.0.5/')).toEqual([
      "command: curl",
      "plain:  -H ",
      'quoted: "Accept: text/plain"',
      "plain:  http://10.20.0.5/",
    ]);
    expect(pieces("  echo done")).toEqual(["plain:   ", "command: echo", "plain:  done"]);
    expect(pieces("#!ipxe")).toEqual(["command: #!ipxe"]);
    expect(pieces("")).toEqual([]);
  });

  it("shows what is filled in for each machine, in a comment too", () => {
    expect(pieces("# For {{ machine.name }}.")).toEqual([
      "comment: # For ",
      "filled: {{ machine.name }}",
      "comment: .",
    ]);
    expect(pieces("{% if arch == 'x86' %}")).toEqual(["filled: {% if arch == 'x86' %}"]);
    expect(pieces("hostname {{ name }} now")).toEqual([
      "command: hostname",
      "plain:  ",
      "filled: {{ name }}",
      "plain:  now",
    ]);
  });
});
