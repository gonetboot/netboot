// SPDX-License-Identifier: Apache-2.0

import type { SnippetFormat } from "@/content/formats";

// Scripts and answer files are easier to read in a few colours: a comment, what a line begins with or what something is
// called, words in quotes, and what Netboot fills in for each machine. Each line is cut into pieces by what they are. It
// is no parser, and what it does not know it leaves plain.
export type Kind = "plain" | "comment" | "command" | "quoted" | "filled";
export interface Piece {
  kind: Kind;
  words: string;
}

// What a line leaves open for the one after it.
export interface Open {
  jinja: string; // what ends the Jinja that has begun
  raw: boolean; // whether what looks like Jinja is none
  folds: number; // in how many {% filter %} it is, which mostly make one line of all that is in them
  until: string; // what ends the comment, the tag or the CDATA of XML that has begun
  block: number; // of YAML: where the line begins whose value is the text under it, and -1 when there is none
  packages: boolean; // of a kickstart: whether each line is only a name
}
export const nothingOpen = (): Open => ({
  jinja: "",
  raw: false,
  folds: 0,
  until: "",
  block: -1,
  packages: false,
});

type Mark = (kind: Kind, from: number, to: number) => void;
type Painter = (line: string, mark: Mark, open: Open, folded: boolean) => void;

// paint cuts a text into its lines, and each of them into pieces. Lines of this length have been cut off there, so what is
// open at their end says nothing about the next one.
export function paint(text: string, format: SnippetFormat = "any", cutAt = Infinity): Piece[][] {
  const open = nothingOpen();
  return text.split("\n").map((line) => {
    const pieces = paintLine(line, format, open);
    if (line.length >= cutAt) {
      open.jinja = "";
      if (open.until === TAG) open.until = "";
    }
    return pieces;
  });
}

const MOST = 10_000; // of a line, because nobody reads on that far

// paintLine cuts one line, and leaves in open what goes on after it.
export function paintLine(line: string, format: SnippetFormat, open: Open): Piece[] {
  const shown = line.slice(0, MOST);
  const kinds = new Array<Kind>(shown.length).fill("plain");
  const mark: Mark = (kind, from, to) => void kinds.fill(kind, from, to);

  // The server reads the Jinja before anybody else reads the file, so it is Jinja wherever it stands: in a comment, or in
  // quotes. The rules of the format get to see something in its place that they know nothing about.
  const folded = open.folds > 0;
  const jinja = jinjaIn(shown, open);
  let rest = shown;
  for (const { from, to, close } of jinja) {
    rest = rest.slice(0, from) + (close === "}}" ? VALUE : TAGS).repeat(to - from) + rest.slice(to);
  }
  PAINTERS[format](rest, mark, open, folded);
  for (const { from, to, close } of jinja) mark(close === "#}" ? "comment" : "filled", from, to);

  const pieces: Piece[] = [];
  for (let at = 0; at < shown.length;) {
    let to = at + 1;
    while (to < shown.length && kinds[to] === kinds[at]) to++;
    pieces.push({ kind: kinds[at]!, words: shown.slice(at, to) });
    at = to;
  }
  if (line.length > MOST) pieces.push({ kind: "plain", words: line.slice(MOST) });
  return pieces;
}

// ---- Jinja

const VALUE = "\uE000"; // stands for each letter of a {{ }}, of which something is left in its place
const TAGS = "\uE001"; // and for those of a {% %} or a {# #}, of which nothing is

const CLOSES: Record<string, string> = { "{{": "}}", "{%": "%}", "{#": "#}" };

interface Jinja {
  from: number;
  to: number;
  close: string;
}

function jinjaIn(line: string, open: Open): Jinja[] {
  const found: Jinja[] = [];
  for (let at = 0; ;) {
    let from = at;
    let inside = at;
    if (!open.jinja) {
      const begins = open.raw ? /\{%-?\s*endraw/g : /\{[{%#]/g;
      begins.lastIndex = at;
      const begin = begins.exec(line);
      if (!begin) return found;
      from = begin.index;
      inside = from + 2;
      open.jinja = CLOSES[begin[0].slice(0, 2)]!;
    }
    const close = open.jinja;
    const to = endOf(line, inside, close);
    found.push({ from, to: to < 0 ? line.length : to, close });
    if (inside > from && close === "%}") follow(/^[-+]?\s*(\w*)/.exec(line.slice(inside, inside + 40))![1]!, open);
    if (to < 0) return found;
    open.jinja = "";
    at = to;
  }
}

// follow keeps count of the tags that say how what is between them is read.
function follow(tag: string, open: Open): void {
  if (tag === "raw" || tag === "endraw") open.raw = tag === "raw";
  if (tag === "filter") open.folds++;
  if (tag === "endfilter") open.folds = Math.max(0, open.folds - 1);
}

// endOf is where Jinja that has begun is over, which it is not at the brackets that are in its quotes.
function endOf(line: string, from: number, close: string): number {
  let at = from;
  if (close !== "#}") {
    const words = /(?:"[^"]*"|'[^']*'|[^"'%}]|[%}](?!\}))*/y;
    words.lastIndex = from;
    words.exec(line);
    at = words.lastIndex;
  }
  const end = line.indexOf(close, at);
  return end < 0 ? -1 : end + 2;
}

// ---- the formats

const COMMENT = /^\s*(?:#(?!!)|rem\s)/;
const COMMAND = /^(\s*)(#!\S+|%?[a-z][\w-]*|\[[\w.:-]+\])(?=\s|$)/;
// Quotes that are never closed go on to the end of the line. An apostrophe opens none.
const QUOTED = /"(?:[^"\\]|\\.)*(?:"|$)|(?<!\w)'[^']*'/g;
const REMARK = /(?<=\s)#.*$/g;
const EITHER = new RegExp(`${QUOTED.source}|${REMARK.source}`, "g");

function marking(line: string, after: number, what: RegExp, mark: Mark): void {
  what.lastIndex = after;
  for (const { 0: words, index } of line.matchAll(what)) {
    mark(words.startsWith("#") ? "comment" : "quoted", index, index + words.length);
  }
}

// Lines that begin with a command, or are a comment. What can stand behind it is not the same in all of them.
const linesWith =
  (behind: RegExp): Painter =>
  (line, mark) => {
    if (COMMENT.test(line)) return mark("comment", 0, line.length);
    const command = COMMAND.exec(line);
    if (command) mark("command", command[1]!.length, command[0].length);
    marking(line, 0, behind, mark);
  };
const script = linesWith(EITHER);
const preseed = linesWith(QUOTED); // where a # after a value is a part of it

const kickstart: Painter = (line, mark, open, folded) => {
  if (!open.packages || line.startsWith("%")) {
    open.packages = line.startsWith("%packages");
    script(line, mark, open, folded);
  } else if (COMMENT.test(line)) mark("comment", 0, line.length);
};

const yaml: Painter = (line, mark, open, folded) => {
  // The text under a | or a > is mostly a script. It goes on for as long as it is indented. Tags do not end it, because
  // they are gone by the time that somebody reads this as YAML, and neither does what they fold into one line.
  if (open.block >= 0) {
    const indented = line.search(/\S/) > open.block;
    if (indented || folded || !line.replaceAll(TAGS, "").trim()) return script(line, mark, open, folded);
    open.block = -1;
  }
  if (COMMENT.test(line)) return mark("comment", 0, line.length);
  const start = /^\s*(?:-\s+(?=\S))*/.exec(line)![0].length;
  const key = /^("[^"]*"|'[^']*'|[^\s#"'{}[\],&*!|>%@`][^#]*?)\s*:(?=\s|$)/.exec(line.slice(start));
  if (key) mark("command", start, start + key[1]!.length);

  // Quotes are none in the middle of a value, only where one begins.
  const after = start + (key ? key[0].length : 0);
  const value = line.slice(after);
  marking(line, after, /^\s*["'[{]/.test(value) ? EITHER : REMARK, mark);
  if (/^\s*[|>][-+\d]*\s*(?:#.*)?$/.test(value)) open.block = key ? start : line.lastIndexOf("-", start);
};

const TAG = ">";
const NEXT: Record<string, RegExp> = {
  "": /<!--|<!\[CDATA\[|<[?/!]?[\w:.\-\uE000]+/g,
  [TAG]: /[?/]?>|"[^"]*(?:"|$)|'[^']*(?:'|$)/g,
  "-->": /--!?>/g,
  "]]>": /\]\]>/g,
};
const ENDS: Record<string, string> = { "<!--": "-->", "<![CDATA[": "]]>" };

const xml: Painter = (line, mark, open) => {
  for (let at = 0; ;) {
    const inside = open.until;
    const next = NEXT[inside]!;
    next.lastIndex = at;
    const found = next.exec(line);
    const to = found ? next.lastIndex : line.length;
    if (inside === "-->") mark("comment", at, to);
    if (!found) return;
    const quoted = /^["']/.test(found[0]);
    if (!inside) open.until = ENDS[found[0]] ?? TAG;
    else if (!quoted) open.until = "";
    if (open.until === "-->") mark("comment", found.index, to);
    else if (inside !== "-->") mark(quoted ? "quoted" : "command", found.index, to);
    at = to;
  }
};

const json: Painter = (line, mark) => {
  for (const { 0: words, 1: colon, index } of line.matchAll(/"(?:[^"\\]|\\.)*(?:"(\s*:)?|$)/g)) {
    mark(colon ? "command" : "quoted", index, index + words.length - (colon?.length ?? 0));
  }
};

const PAINTERS: Record<SnippetFormat, Painter> = {
  preseed,
  kickstart,
  "cloud-init": yaml,
  autoyast: xml,
  unattend: xml,
  ignition: json,
  other: script,
  any: script,
};
