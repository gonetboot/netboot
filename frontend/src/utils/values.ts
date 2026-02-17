// SPDX-License-Identifier: Apache-2.0

// Names and what each is: the variables that answer files are given, and the files of Windows PE.
export type Values = Record<string, string>;

// withValue is the same with one of them set, and without it where there is nothing to say.
export function withValue(all: Values, name: string, value: string): Values {
  const others = Object.fromEntries(Object.entries(all).filter(([other]) => other !== name));
  return value ? { ...others, [name]: value } : others;
}

// wrongWith is what is wrong with one of them, for one that has a field of its own. The server says it of the first that it
// finds something wrong with, in a sentence that begins with its name.
export const wrongWith = (name: string, said = ""): string =>
  said.startsWith(`${name} `) ? `This${said.slice(name.length)}` : "";
