// SPDX-License-Identifier: Apache-2.0

// count is how many there are of something: 1 machine, 24 machines.
export function count(n: number, one: string, several = `${one}s`): string {
  return `${n.toLocaleString("en-US")} ${n === 1 ? one : several}`;
}

// inWords is a small number in words, for a sentence, and any other in figures.
export const inWords = (n: number): string => SMALL[n] ?? n.toLocaleString("en-US");
const SMALL = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"];

// listed puts words one after another as in a sentence: a phone, a tablet and a computer.
export function listed(words: string[]): string {
  return words.length < 2 ? words.join() : `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;
}

// some is names as a sentence has them: all of a few, and of many the first and how many more there are. Of those that are
// counted elsewhere (all), the first four are enough.
export const some = (names: string[], all = names.length): string =>
  listed(all > 4 ? [...names.slice(0, 3), `${(all - 3).toLocaleString("en-US")} more`] : names);

// capital begins words with a capital letter, for where they stand by themselves: Yesterday.
export const capital = (words: string): string => words.charAt(0).toUpperCase() + words.slice(1);

// sentence is words that somebody wrote, with the full stop that they may have left out.
export const sentence = (words: string): string => (/[.!?…]$/.test(words) ? words : `${words}.`);
