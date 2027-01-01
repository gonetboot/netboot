// SPDX-License-Identifier: Apache-2.0

// What can happen to a machine. The server writes it down as it happens (services/history).
export type EventKind =
  | "added"
  | "to_install" // somebody asked for it
  | "to_start" // the same for what does not install
  | "booted"
  | "started" // to install
  | "finished"
  | "stopped"
  | "own_disk"
  | "stranger"; // a machine that nobody has added asked to boot

// What there is to know of it. Everything is called as it was then, and is empty where it says nothing.
export interface Happened {
  machine: object | null; // that it happened to, and nothing for as long as nobody has added it
  system: string; // what was installed or started
  person: string; // who did it, where it was not the machine
  detail: string; // why, in a sentence
  seconds: number; // that an install took
}

// How each is said. It goes on after the name of the machine, as in "web03 began installing Debian 13", and stands by
// itself with a capital.
export const EVENTS: Record<EventKind, (what: Happened) => string> = {
  added: ({ person }) => `was added${by(person)}`,
  to_install: ({ person }) => `was asked to install${by(person)}`,
  to_start: ({ system, person }) => `was asked to start ${system}${by(person)}`,
  booted: () => "fetched its boot script",
  started: ({ system }) => `began installing ${system}`,
  // An installer that never reported back is only known to be done because somebody says so.
  finished: ({ system, person, seconds }) =>
    `finished installing ${system}, ${person ? `according to ${person}` : `in ${taken(seconds)}`}`,
  stopped: ({ detail }) => `stopped${because(detail)}`,
  own_disk: ({ person, detail }) => `was sent to its own disk${by(person)}${because(detail)}`,
  stranger: ({ machine }) => `asked to boot, ${machine ? "before it was added" : "and nobody has added it"}`,
};

const by = (person: string): string => (person ? ` by ${person}` : "");

// taken is how long an install took.
export function taken(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  if (minutes < 1) return "less than a minute";
  return minutes === 1 ? "1 minute" : `${minutes.toLocaleString("en-US")} minutes`;
}

// Why is a sentence of its own, said at the time: "It has nothing to boot." goes on as ", it had nothing to boot".
function because(sentence: string): string {
  const why = sentence.replace(/\.$/, "");
  if (!why) return "";
  return why.startsWith("It ") ? `, it ${why.slice(3).replace(/^has /, "had ")}` : `: ${why}`;
}
