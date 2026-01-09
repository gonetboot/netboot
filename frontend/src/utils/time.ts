// SPDX-License-Identifier: Apache-2.0

// Times as people say them. The words are English, as all of the interface is, and the clock is the one that the browser
// is set to: 2:31 PM, or 14:31.

const english = navigator.languages.find((language) => /^en\b/.test(language)) ?? "en-US";
const { hour12 } = new Intl.DateTimeFormat(undefined, { hour: "numeric" }).resolvedOptions();

const clockFormat = new Intl.DateTimeFormat(english, { hour: "numeric", minute: "2-digit", hour12 });

// clock is the time of day.
export const clock = (at: Date): string => clockFormat.format(at).replace(/\s/, "\u00a0");

const dayFormat = new Intl.DateTimeFormat(english, { weekday: "long", month: "long", day: "numeric" });

// day is a day of this year: Saturday, December 23.
export const day = (at: Date): string => dayFormat.format(at);

// greeting is what one says at that time of day.
export function greeting(at: Date): string {
  const hour = at.getHours();
  if (hour >= 5 && hour < 12) return "Good morning";
  return hour >= 12 && hour < 18 ? "Good afternoon" : "Good evening";
}
