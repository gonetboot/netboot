// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { browserOf } from "@/utils/browser";

const WEBKIT = "AppleWebKit/605.1.15 (KHTML, like Gecko)";
const BLINK = "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0";

describe("what a browser says it is", () => {
  it.each([
    [
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:146.0) Gecko/20100101 Firefox/146.0",
      "Firefox on a Mac",
      "laptop",
    ],
    [
      `Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) ${WEBKIT} Version/26.1 Safari/605.1.15`,
      "Safari on a Mac",
      "laptop",
    ],
    [`Mozilla/5.0 (Windows NT 10.0; Win64; x64) ${BLINK} Safari/537.36`, "Chrome on Windows", "pc-display"],
    [`Mozilla/5.0 (Windows NT 10.0; Win64; x64) ${BLINK} Safari/537.36 Edg/143.0.0.0`, "Edge on Windows", "pc-display"],
    [`Mozilla/5.0 (X11; Linux x86_64) ${BLINK} Safari/537.36 OPR/126.0.0.0`, "Opera on Linux", "pc-display"],
    [`Mozilla/5.0 (X11; CrOS x86_64 16433.41.0) ${BLINK} Safari/537.36`, "Chrome on a Chromebook", "laptop"],
    [
      `Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) ${WEBKIT} Version/26.1 Mobile/15E148 Safari/604.1`,
      "Safari on an iPhone",
      "phone",
    ],
    [
      `Mozilla/5.0 (iPad; CPU OS 26_1 like Mac OS X) ${WEBKIT} CriOS/143.0 Mobile/15E148 Safari/604.1`,
      "Chrome on an iPad",
      "tablet",
    ],
    [`Mozilla/5.0 (Linux; Android 16; K) ${BLINK} Mobile Safari/537.36`, "Chrome on Android", "phone"],
    [
      `Mozilla/5.0 (Linux; Android 16; K) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/29.0 Chrome/136.0.0.0 Safari/537.36`,
      "Samsung Internet on an Android tablet",
      "tablet",
    ],
  ])("%s", (line, name, icon) => {
    expect(browserOf(line)).toMatchObject({ name, icon });
  });

  it("is the name it gives when it is something else, and a browser when it gives none", () => {
    expect(browserOf("curl/8.7.1")).toEqual({ name: "curl", kind: "computer", icon: "window" });
    expect(browserOf("Mozilla/5.0 (Haiku) Something/1.0").name).toBe("A browser");
    expect(browserOf("").name).toBe("A browser");
  });
});
