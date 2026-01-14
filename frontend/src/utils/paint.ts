// SPDX-License-Identifier: Apache-2.0

// Scripts and answer files are easier to read in a few colours. Each line is cut into pieces by what they are: a comment,
// the command it begins with, words in quotes, and what Netboot fills in for each machine. It is no parser, and what it
// does not know it leaves plain.
export type Kind = "plain" | "comment" | "command" | "quoted" | "filled";
export interface Piece {
  kind: Kind;
  words: string;
}

const FILLED = /(\{%.*?%\}|\{\{.*?\}\})/;

export function paint(line: string): Piece[] {
  if (/^\s*#(?!!)/.test(line)) {
    return line.split(FILLED).flatMap((words, i) => piece(i % 2 ? "filled" : "comment", words));
  }
  return line.split(FILLED).flatMap((words, i) => {
    if (i % 2) return piece("filled", words);
    const command = i === 0 ? /^(\s*)(#!\S+|%?[a-z][\w-]*)(?=\s|$)/.exec(words) : null;
    const rest = command ? words.slice(command[0].length) : words;
    return [
      ...(command ? [...piece("plain", command[1]!), ...piece("command", command[2]!)] : []),
      ...rest.split(/(".*?")/).flatMap((part, j) => piece(j % 2 ? "quoted" : "plain", part)),
    ];
  });
}

const piece = (kind: Kind, words: string): Piece[] => (words ? [{ kind, words }] : []);
