// SPDX-License-Identifier: Apache-2.0

import { capital, count } from "@/utils/words";

// Times as people say them. The words are English, as all of the interface is, and the clock is the one that the browser
// is set to: 2:31 PM, or 14:31.

const english = navigator.languages.find((language) => /^en\b/.test(language)) ?? "en-US";
const { hour12 } = new Intl.DateTimeFormat(undefined, { hour: "numeric" }).resolvedOptions();

const clockFormat = new Intl.DateTimeFormat(english, { hour: "numeric", minute: "2-digit", hour12 });

// clock is the time of day.
export const clock = (at: Date): string => clockFormat.format(at).replace(/\s/, "\u00a0");

const secondsFormat = new Intl.DateTimeFormat(english, {
  hour: "numeric",
  minute: "2-digit",
  second: "2-digit",
  hour12,
});

const dayFormat = new Intl.DateTimeFormat(english, { weekday: "long", month: "long", day: "numeric" });

// day is a day of this year: Saturday, December 23.
export const day = (at: Date): string => dayFormat.format(at);

// A date says its year only when that is not the one it is.
function dates(month: "long" | "short"): (at: Date, now?: Date) => string {
  const thisYear = new Intl.DateTimeFormat(english, { month, day: "numeric" });
  const another = new Intl.DateTimeFormat(english, { month, day: "numeric", year: "numeric" });
  return (at, now = new Date()) =>
    (at.getFullYear() === now.getFullYear() ? thisYear : another).format(at).replaceAll(" ", "\u00a0");
}

// date is a day in a sentence, and shortDate one in a list: December 23, and Dec 23.
export const date = dates("long");
export const shortDate = dates("short");

const monthFormat = new Intl.DateTimeFormat(english, { month: "short", year: "numeric" });

// month is one of any year: Jun 2028.
export const month = (at: Date): string => monthFormat.format(at).replaceAll(" ", "\u00a0");

// dayFrom is the beginning of a day that the server says as 2028-06-30, where whoever reads it is.
export const dayFrom = (text: string): Date => new Date(`${text}T00:00`);

// ago is how long ago something was, for as long as that is easier to grasp than when it was. It goes after a word, as in
// "last used 4 min ago", and in a sentence as in "it was last used 4 minutes ago" or "on December 17".
export function ago(at: Date, now: Date, inASentence = false): string {
  const minutes = Math.floor((now.getTime() - at.getTime()) / 60_000);
  if (minutes < 1) return "just now"; // or a little ahead, where two clocks do not quite agree
  if (minutes < 60) return inASentence ? `${count(minutes, "minute")} ago` : `${minutes}\u00a0min ago`;
  const days = Math.round((midnight(now) - midnight(at)) / 86_400_000);
  if (days === 0) return `${count(Math.floor(minutes / 60), "hour")} ago`;
  if (days === 1) return "yesterday";
  return inASentence ? `on ${date(at, now)}` : shortDate(at, now);
}

// began is when something was, after such a word: began at 2:28 PM, began yesterday, and began on December 17.
export const began = (at: Date, now: Date): string =>
  midnight(at) === midnight(now) ? `at ${clock(at)}` : ago(at, now, true);

// lasting is for how long something has gone on: 20 minutes, 3 hours, or 2 days.
export function lasting(from: Date, now: Date): string {
  const minutes = Math.floor((now.getTime() - from.getTime()) / 60_000);
  if (minutes < 60) return count(minutes, "minute");
  const hours = Math.floor(minutes / 60);
  return hours < 48 ? count(hours, "hour") : count(Math.floor(hours / 24), "day");
}

// A day that is near has a word, and any other its date.
function dayOf(at: Date, now: Date, written = shortDate): string {
  const days = Math.round((midnight(now) - midnight(at)) / 86_400_000);
  return ["tomorrow", "today", "yesterday"][days + 1] ?? written(at, now);
}

// onDay is the day of something: Today, or Dec 17, or with room for it December 17.
export const onDay = (at: Date, now: Date, inFull = false): string =>
  capital(dayOf(at, now, inFull ? date : shortDate));

// when is the day and the time of something: Today, 9:00 AM, and in a sentence as in "until tomorrow, 9:00 AM".
export const when = (at: Date, now: Date, inASentence = false): string =>
  `${inASentence ? dayOf(at, now) : onDay(at, now)}, ${clock(at)}`;

// byDay puts what happened, in the order that it did, under the day of each: Today, Yesterday, or Monday, December 18.
export function byDay<T extends { at: string }>(events: T[], now: Date): { name: string; events: T[] }[] {
  const days: { name: string; events: T[] }[] = [];
  for (const event of events) {
    const at = new Date(event.at);
    const name = ["Today", "Yesterday"][Math.round((midnight(now) - midnight(at)) / 86_400_000)] ?? day(at);
    if (days.at(-1)?.name !== name) days.push({ name, events: [] });
    days.at(-1)!.events.push(event);
  }
  return days;
}

// briefly is when something was, in as little room as there is: the time of day, and the day once that is over.
export const briefly = (at: Date, now: Date): string =>
  midnight(at) === midnight(now) ? clock(at) : shortDate(at, now);

// ends is when something that goes on will be over, after that word: ends at 3:30 PM, and ends tomorrow, 9:00 AM.
export function ends(at: Date, now: Date): string {
  return midnight(at) === midnight(now) ? `at ${clock(at)}` : when(at, now, true);
}

// since is when something began that has gone on, after that word: since 2:20 PM, and since yesterday, 2:20 PM.
export const since = (at: Date, now: Date): string =>
  midnight(at) === midnight(now) ? clock(at) : when(at, now, true);

// exactly is when something was to the second, with its day once that is over: 2:31:47 PM, or Dec 22, 2:31:47 PM.
export function exactly(at: Date, now: Date): string {
  const time = secondsFormat.format(at).replace(/\s/, "\u00a0");
  return midnight(at) === midnight(now) ? time : `${shortDate(at, now)}, ${time}`;
}

// toTheSecond is only the time of day, for steps that come within minutes of each other: 2:31:47.
export const toTheSecond = (at: Date): string =>
  secondsFormat
    .formatToParts(at)
    .filter(({ type }) => type !== "dayPeriod")
    .map(({ value }) => value)
    .join("")
    .trim();

// roughly is how long something will take, for as long as nobody can say it better: about 4 minutes, and about an hour.
export function roughly(seconds: number): string {
  if (seconds < 45) return "less than a minute";
  const minutes = Math.round(seconds / 60);
  if (minutes < 55) return `about ${minutes === 1 ? "a minute" : `${minutes} minutes`}`;
  const hours = Math.round(minutes / 60);
  return `about ${hours === 1 ? "an hour" : `${hours} hours`}`;
}

const midnight = (at: Date): number => new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime();

// greeting is what one says at that time of day.
export function greeting(at: Date): string {
  const hour = at.getHours();
  if (hour >= 5 && hour < 12) return "Good morning";
  return hour >= 12 && hour < 18 ? "Good afternoon" : "Good evening";
}
