// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import type { SnippetFormat } from "@/content/formats";
import { nothingOpen, paint, paintLine } from "@/utils/paint";

// What a text is cut into, but for what is left plain.
const colours = (format: SnippetFormat, ...lines: string[]): string[] =>
  paint(lines.join("\n"), format)
    .flat()
    .filter(({ kind }) => kind !== "plain")
    .map(({ kind, words }) => `${kind}: ${words}`);

describe("the colours of a script", () => {
  it("are for what it is made of, and nothing of it is lost", () => {
    const line = '  d-i passwd/username string "{{ user }}" and more';
    const words = paint(line)[0]!.map((piece) => piece.words);
    expect(words.join("")).toBe(line);
    expect(paint('  curl -H "Accept: text/plain" http://10.20.0.5/')[0]).toEqual([
      { kind: "plain", words: "  " },
      { kind: "command", words: "curl" },
      { kind: "plain", words: " -H " },
      { kind: "quoted", words: '"Accept: text/plain"' },
      { kind: "plain", words: " http://10.20.0.5/" },
    ]);
    expect(paint("")).toEqual([[]]);
  });

  it("tell a comment from what only looks like one", () => {
    expect(colours("any", "#!ipxe", "  # what it is for", "sed 's|#a|#b|' f # and why", "echo $# don't")).toEqual([
      "command: #!ipxe",
      "comment:   # what it is for",
      "command: sed",
      "quoted: 's|#a|#b|'",
      "comment: # and why",
      "command: echo",
    ]);
    expect(colours("unattend", "<a>", "rem not here"), "but only in a script").toEqual(["command: <a>"]);
    expect(colours("other", "rem What Windows runs.", "[global]", 'keyboard = "us"')).toEqual([
      "comment: rem What Windows runs.",
      "command: [global]",
      "command: keyboard",
      'quoted: "us"',
    ]);
  });

  it("go on to the end of the line where quotes are never closed, and no further", () => {
    expect(colours("any", 'echo "one', "two")).toEqual(["command: echo", 'quoted: "one', "command: two"]);
  });

  it("stop where nobody reads on", () => {
    const pieces = paint(`${"x ".repeat(5_000)}"y"`)[0]!;
    expect(pieces.at(-1)).toEqual({ kind: "plain", words: '"y"' });
  });
});

describe("what is filled in for each machine", () => {
  it("is seen in a comment and in quotes too", () => {
    expect(colours("any", "# For {{ machine.name }}.", 'url "{{ repo_url }}/x"', "{% if arch == 'x86' %}")).toEqual([
      "comment: # For ",
      "filled: {{ machine.name }}",
      "comment: .",
      "command: url",
      'quoted: "',
      "filled: {{ repo_url }}",
      'quoted: /x"',
      "filled: {% if arch == 'x86' %}",
    ]);
  });

  it("goes on over several lines, and is not over at the brackets in its quotes", () => {
    expect(colours("any", '{% set all = {"a": "%}",', '  "b": {}} %} echo "x"', "{{ '}}' }} on")).toEqual([
      'filled: {% set all = {"a": "%}",',
      'filled:   "b": {}} %}',
      'quoted: "x"',
      "filled: {{ '}}' }}",
    ]);
  });

  it("is a comment where it is one, and nothing at all where it is only written down", () => {
    expect(
      colours("any", "{# not {{ sent }}", "at all #} echo", "{% raw %}{{ a }}", "{{ b }} {%- endraw %} {{ c }}"),
    ).toEqual([
      "comment: {# not {{ sent }}",
      "comment: at all #}",
      "filled: {% raw %}",
      "filled: {%- endraw %}",
      "filled: {{ c }}",
    ]);
  });

  it("says nothing about the next line where its own has been cut off", () => {
    const lines = "network --device={{ primary.mac\nreboot\n<a\n<b";
    expect(paint(lines, "kickstart", 30)[1]).toEqual([{ kind: "command", words: "reboot" }]);
    expect(paint(lines, "kickstart")[1]).toEqual([{ kind: "filled", words: "reboot" }]);
    expect(paint('<unattend xmlns="urn:sch\n<settings>', "unattend", 20)[1]).toEqual([
      { kind: "command", words: "<settings>" },
    ]);
  });
});

describe("the colours of an answer file", () => {
  it("take the # in a value of a preseed for a part of it", () => {
    expect(colours("preseed", "# Accounts", "d-i passwd/root-password string a #b")).toEqual([
      "comment: # Accounts",
      "command: d-i",
    ]);
  });

  it("find the sections of a kickstart, and leave the names of packages alone", () => {
    expect(
      colours("kickstart", "lang C # the zone", "%packages --x", "# all of them", "curl", "%end", "%post", "curl x"),
    ).toEqual([
      "command: lang",
      "comment: # the zone",
      "command: %packages",
      "comment: # all of them",
      "command: %end",
      "command: %post",
      "command: curl",
    ]);
  });

  it("tell the keys of YAML from its values, and the script under one from both", () => {
    expect(
      colours(
        "cloud-init",
        "#cloud-config",
        "autoinstall:",
        "  version: 1 # of the format",
        "  {{ name }}:",
        '  zone: "UTC" # it is {{ zone }}',
        "  late-commands:",
        "    - |",
        "      echo {{ hostname }}",
        "      # read by the shell",
        "",
        "{% if x %}",
        "      reboot",
        "  storage: {'a': [\"b\"]}",
      ),
    ).toEqual([
      "comment: #cloud-config",
      "command: autoinstall",
      "command: version",
      "comment: # of the format",
      "filled: {{ name }}",
      "command: zone",
      'quoted: "UTC"',
      "comment: # it is ",
      "filled: {{ zone }}",
      "command: late-commands",
      "command: echo",
      "filled: {{ hostname }}",
      "comment:       # read by the shell",
      "filled: {% if x %}",
      "command: reboot",
      "command: storage",
      "quoted: 'a'",
      'quoted: "b"',
    ]);
  });

  it("take the quotes in the middle of a value of YAML for a part of it", () => {
    expect(colours("cloud-init", '- curl -X POST "{{ url }}" || true', "- say 'it'")).toEqual(["filled: {{ url }}"]);
  });

  it("know where the script under a key of YAML is over, in a list as well", () => {
    expect(colours("cloud-init", "- content: |", "    echo", "  path: /x", "- >-", "  text", "- a: b")).toEqual([
      "command: content",
      "command: echo",
      "command: path",
      "command: text",
      "command: a",
    ]);
  });

  it("go on with a script that a filter makes one line of, however it is indented", () => {
    expect(
      colours(
        "cloud-init",
        "  early-commands:",
        "    - |",
        "      sh -c '{% filter oneline %}",
        "sed -i x /f",
        "{% endfilter %}'",
        "  locale: C",
      ),
    ).toEqual([
      "command: early-commands",
      "command: sh",
      "filled: {% filter oneline %}",
      "command: sed",
      "filled: {% endfilter %}",
      "command: locale",
    ]);
  });

  it("tell the tags of XML from what is between them", () => {
    expect(
      colours(
        "unattend",
        '<?xml version="1.0"?>',
        "<!-- for",
        "{{ hostname }} -->",
        '<component name="{{ name }}"',
        "  lang='en' />",
        "<Name>{{ computer | e }}</Name>",
        "<Command><![CDATA[a <b>",
        "c]]></Command>",
      ),
    ).toEqual([
      "command: <?xml",
      'quoted: "1.0"',
      "command: ?>",
      "comment: <!-- for",
      "filled: {{ hostname }}",
      "comment:  -->",
      "command: <component",
      'quoted: "',
      "filled: {{ name }}",
      'quoted: "',
      "quoted: 'en'",
      "command: />",
      "command: <Name>",
      "filled: {{ computer | e }}",
      "command: </Name>",
      "command: <Command><![CDATA[",
      "command: ]]></Command>",
    ]);
  });

  it("tell the names of JSON from its strings", () => {
    expect(colours("ignition", '{ "version": "3.4.0", "{{ a }}" : true, "x:')).toEqual([
      'command: "version"',
      'quoted: "3.4.0"',
      'command: "',
      "filled: {{ a }}",
      'command: "',
      'quoted: "x:',
    ]);
  });

  it("are quick for a line that is only made to be slow", () => {
    const began = performance.now();
    for (const format of ["any", "preseed", "kickstart", "cloud-init", "unattend", "ignition"] as const) {
      for (const words of ['"\\', "'", "{{ ", "{%", '{{ "', "<!--", "<a '", ": ", "- ", "# "]) {
        paintLine(words.repeat(20_000), format, nothingOpen());
      }
    }
    expect(performance.now() - began).toBeLessThan(2_000);
  });
});
