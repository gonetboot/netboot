// SPDX-License-Identifier: Apache-2.0

// What a browser says it is, for people: Firefox on a Mac.
export interface Browser {
  name: string;
  kind: "phone" | "tablet" | "computer";
  icon: string;
}

// The first that is in the line is it. Nearly all of them say they are Safari as well, and many that they are Chrome.
const BROWSERS: [RegExp, string][] = [
  [/Edg(e|A|iOS)?\//, "Edge"],
  [/OPR\/|OPT\//, "Opera"],
  [/SamsungBrowser\//, "Samsung Internet"],
  [/Firefox\/|FxiOS\//, "Firefox"],
  [/Chrome\/|CriOS\/|Chromium\//, "Chrome"],
  [/Version\/.*Safari\//, "Safari"],
];
const SYSTEMS: [RegExp, string, Browser["kind"], string][] = [
  [/iPhone|iPod/, "an iPhone", "phone", "phone"],
  [/iPad/, "an iPad", "tablet", "tablet"],
  [/Android.*Mobile/, "Android", "phone", "phone"],
  [/Android/, "an Android tablet", "tablet", "tablet"],
  [/Mac OS X|Macintosh/, "a Mac", "computer", "laptop"],
  [/Windows/, "Windows", "computer", "pc-display"],
  [/CrOS/, "a Chromebook", "computer", "laptop"],
  [/Linux|BSD/, "Linux", "computer", "pc-display"],
];

// browserOf reads the line that a browser sends with every request. Something else that signs in, such as a script, goes
// by the name it gives.
export function browserOf(line: string): Browser {
  const browser = BROWSERS.find(([is]) => is.test(line))?.[1] ?? (/^Mozilla/.test(line) ? "" : line.split(/[/ ]/)[0]);
  const [, on, kind, icon] = SYSTEMS.find(([is]) => is.test(line)) ?? [null, "", "computer" as const, "window"];
  const name = [browser || "A browser", on].filter(Boolean).join(" on ");
  return { name, kind, icon };
}
