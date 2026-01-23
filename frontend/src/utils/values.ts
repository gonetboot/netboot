// SPDX-License-Identifier: Apache-2.0

// Names and what each is: the variables that answer files are given, and the files of Windows PE.
export type Values = Record<string, string>;

// withValue is the same with one of them set, and without it where there is nothing to say.
export function withValue(all: Values, name: string, value: string): Values {
  const others = Object.fromEntries(Object.entries(all).filter(([other]) => other !== name));
  return value ? { ...others, [name]: value } : others;
}
