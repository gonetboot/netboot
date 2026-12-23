// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import {
  dayFrom,
  month,
  ago,
  began,
  briefly,
  clock,
  date,
  day,
  ends,
  exactly,
  greeting,
  lasting,
  onDay,
  roughly,
  shortDate,
  since,
  toTheSecond,
  when,
} from "@/utils/time";

const at = (hour: number, minute = 0): Date => new Date(2000, 11, 23, hour, minute);

describe("times", () => {
  it("are said as people say them", () => {
    expect(["2:31\u00a0PM", "14:31"]).toContain(clock(at(14, 31))); // by the clock of whoever runs this
    expect(day(at(14))).toBe("Saturday, December 23");
  });

  it("greet by the time of day", () => {
    expect([4, 5, 11, 12, 17, 18, 23].map((hour) => greeting(at(hour)))).toEqual([
      "Good evening",
      "Good morning",
      "Good morning",
      "Good afternoon",
      "Good afternoon",
      "Good evening",
      "Good evening",
    ]);
  });

  it("have the year in a date only when it is another one", () => {
    const now = at(12);
    expect(date(new Date(2000, 8, 14), now)).toBe("September\u00a014");
    expect(date(new Date(2001, 2, 1), now)).toBe("March\u00a01,\u00a02001");
    expect(shortDate(new Date(2000, 10, 12), now)).toBe("Nov\u00a012");
    expect(shortDate(new Date(1999, 10, 12), now)).toBe("Nov\u00a012,\u00a01999");
    expect(month(dayFrom("2002-06-30"))).toBe("Jun\u00a02002");
    expect(dayFrom("2002-06-30")).toEqual(new Date(2002, 5, 30));
  });

  it("are so long ago while that is easier to grasp, and then a day", () => {
    const now = at(14, 31);
    const said = (then: Date): string[] => [ago(then, now), ago(then, now, true)];
    expect(said(at(14, 32))).toEqual(["just now", "just now"]); // by a clock that is a little ahead
    expect(said(at(14, 30))).toEqual(["1\u00a0min ago", "1 minute ago"]);
    expect(said(at(14, 27))).toEqual(["4\u00a0min ago", "4 minutes ago"]);
    expect(said(at(13, 31))).toEqual(["1 hour ago", "1 hour ago"]);
    expect(said(at(0, 5))).toEqual(["14 hours ago", "14 hours ago"]);
    expect(said(new Date(2000, 11, 22, 23, 50))).toEqual(["yesterday", "yesterday"]);
    expect(said(new Date(2000, 11, 17, 15))).toEqual(["Dec\u00a017", "on December\u00a017"]);
    expect(ago(new Date(2000, 11, 22, 23, 50), at(0, 10))).toBe("20\u00a0min ago");
  });

  it("go on after a word, or say for how long", () => {
    const now = at(14, 32);
    const then = [at(11, 20), new Date(2000, 11, 22, 11, 20), new Date(2000, 10, 30, 15)];
    expect(then.map((one) => `It began ${began(one, now)}.`)).toEqual([
      `It began at ${clock(at(11, 20))}.`,
      "It began yesterday.",
      "It began on November\u00a030.",
    ]);
    expect([at(14, 12), at(12, 30), ...then].map((one) => lasting(one, now))).toEqual([
      "20 minutes",
      "2 hours",
      "3 hours",
      "27 hours",
      "22 days",
    ]);
  });

  it("have their day with them where it is not plain", () => {
    const now = at(9, 30);
    const time = clock(at(9));
    const days = [17, 22, 23, 24, 25].map((date) => new Date(2000, 11, date, 9));
    expect(days.map((then) => when(then, now))).toEqual([
      `Dec\u00a017, ${time}`,
      `Yesterday, ${time}`,
      `Today, ${time}`,
      `Tomorrow, ${time}`,
      `Dec\u00a025, ${time}`,
    ]);
    expect(days.slice(1).map((then) => when(then, now, true))).toEqual([
      `yesterday, ${time}`,
      `today, ${time}`,
      `tomorrow, ${time}`,
      `Dec\u00a025, ${time}`,
    ]);
    expect(days.slice(2).map((then) => ends(then, now))).toEqual([
      `at ${time}`,
      `tomorrow, ${time}`,
      `Dec\u00a025, ${time}`,
    ]);
    expect(days.slice(0, 3).map((then) => since(then, now))).toEqual([
      `Dec\u00a017, ${time}`,
      `yesterday, ${time}`,
      time,
    ]);
    expect(days.slice(0, 4).map((then) => onDay(then, now))).toEqual(["Dec\u00a017", "Yesterday", "Today", "Tomorrow"]);
    expect(days.slice(0, 2).map((then) => onDay(then, now, true))).toEqual(["December\u00a017", "Yesterday"]);
    expect(days.slice(0, 3).map((then) => briefly(then, now))).toEqual(["Dec\u00a017", "Dec\u00a022", time]);
    const seconds = exactly(new Date(2000, 11, 23, 9, 0, 7), now);
    expect(seconds).toMatch(/^0?9:00:07(\u00a0AM)?$/);
    expect(exactly(new Date(2000, 11, 22, 9, 0, 7), now)).toBe(`Dec\u00a022, ${seconds}`);
    expect(toTheSecond(new Date(2000, 11, 22, 9, 0, 7))).toMatch(/^0?9:00:07$/);
  });

  it("say about how long something will take", () => {
    expect([0, 44, 45, 89, 90, 240, 3269, 3270, 5369, 5370, 10_800].map(roughly)).toEqual([
      "less than a minute",
      "less than a minute",
      "about a minute",
      "about a minute",
      "about 2 minutes",
      "about 4 minutes",
      "about 54 minutes",
      "about an hour",
      "about an hour",
      "about 2 hours",
      "about 3 hours",
    ]);
  });
});
