// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, type Opened } from "@/__tests__/app";
import { refuse, signedIn, STATUS, type Answer } from "@/__tests__/server";
import type { Https, HttpsSettings } from "@/features/server-settings/api";
import { leave } from "@/utils/leave";

vi.mock("@/utils/leave", () => ({ leave: vi.fn() }));
beforeEach(() => void vi.useFakeTimers({ now: new Date(2000, 11, 28, 14, 31), toFake: ["Date"] }));
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.mocked(leave).mockClear();
});

const CHANGE = "PATCH /settings/https";
const OWN = {
  names: ["netboot.example.net", "10.20.0.5"],
  issuer: "",
  from: new Date(2000, 11, 28).toISOString(),
  until: new Date(2003, 2, 31).toISOString(),
  sha256: "7C:41",
};
const BROUGHT = { ...OWN, issuer: "Example Issuing CA", sha256: "9A:E2" };
const https = (settings: Partial<HttpsSettings> = {}, more: Partial<Https> = {}): Https => ({
  settings: { https_enabled: "false", https_addr: "", https_redirect: "false", ...settings },
  certificate: null,
  status: "off",
  port: 0,
  why: "",
  ...more,
});
const runs = (more: Partial<Https> = {}, settings: Partial<HttpsSettings> = {}): Https =>
  https({ https_enabled: "true", ...settings }, { status: "listening", port: 443, certificate: OWN, ...more });

const GENERAL = {
  settings: { public_url: "", trusted_proxies: "", log_level: "info", log_requests: "true" },
  proxy: null,
  metrics: { token: false, made_at: null },
  server: {
    version: "1",
    started_at: OWN.from,
    address: "0.0.0.0:8080",
    engine: "SQLite",
    database: "",
    files: "",
    images: "",
  },
  disk: null,
};
const open = (is: Https, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/settings/general", {
    "GET /auth": signedIn(),
    "GET /settings/general": GENERAL,
    "GET /settings/https": is,
    ...more,
  });
// at has the browser be somewhere, which it cannot really go to in here.
const at = (address: string): void => void vi.stubGlobal("location", new URL(address));

const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const tile = (page: Opened): ReturnType<Opened["app"]["get"]> =>
  page.app.findAll(".card").find((one) => one.find("h2").exists() && one.get("h2").text() === "HTTPS")!;
const says = (page: Opened): string => plain(tile(page).get(".nb-rows").text());
const facts = (page: Opened): string[] =>
  tile(page)
    .findAll("dd")
    .map((one) => plain(one.text()));
const sent = (page: Opened): unknown => page.server.asked.mock.calls.findLast(([what]) => what === CHANGE)?.[1];

describe("HTTPS for the pages", () => {
  it("is turned on with a press, and says then where it is", async () => {
    at("http://netboot.example.net:8080/settings/general");
    const page = await open(https());
    expect(says(page)).toBe("Off Passwords that are typed into these pages can be read on their way");
    await page.press("Turn on…");
    page.server.answers[CHANGE] = page.server.answers["GET /settings/https"] = runs();
    await page.press("Turn it on");
    expect(sent(page), "nothing has to be brought").toEqual({ https_enabled: "true" });
    expect(says(page)).toBe("At port 443 Browsers can still come over plain HTTP too");
    expect(facts(page)).toEqual([
      "Made by Netboot Browsers ask once whether to trust it",
      "netboot.example.net and 10.20.0.5",
      "Mar 31, 2003",
    ]);
    const link = tile(page).get("a");
    expect([link.text(), link.attributes("href")]).toEqual([
      "Open this page there",
      "https://netboot.example.net/settings/general",
    ]);
    expect(leave).not.toHaveBeenCalled();
  });

  it("takes a certificate that somebody brings, from files as well", async () => {
    const page = await open(https());
    await page.press("Turn on…");
    await page.app.get<HTMLInputElement>("input[value=brought]").setValue();
    const act = page.app.get(".nb-make [type=submit]");
    expect(act.attributes("disabled"), "the server would make one of its own").toBeDefined();

    const files = page.app.get<HTMLInputElement>("input[type=file]");
    const file = (text: string): File => new File([text], "netboot.pem");
    const [leaf, chain, key] = ["CERTIFICATE", "CERTIFICATE", "PRIVATE KEY"].map(
      (kind, i) => `-----BEGIN ${kind}-----\n${i}\n-----END ${kind}-----\n`,
    ) as [string, string, string];
    Object.defineProperty(files.element, "files", { value: [file(leaf), file(key), file(chain)] });
    await files.trigger("change");
    await vi.waitFor(() => expect(page.field("Certificate").value).toBe(`${leaf.trim()}\n${chain}`));
    expect(page.field("Private key").value).toBe(key);

    const wrong = "This key does not belong to that certificate.";
    page.server.answers[CHANGE] = refuse(422, `https_private_key: ${wrong}`, { fields: { https_private_key: wrong } });
    await page.fill("Port", "8443");
    await page.press("Turn it on");
    expect(sent(page)).toEqual({
      https_enabled: "true",
      https_addr: "8443",
      https_certificate: `${leaf.trim()}\n${chain}`,
      https_private_key: key,
    });
    expect(page.app.get(".nb-make .invalid-feedback").text()).toContain(wrong);
    expect(page.app.find(".nb-make [role=alert].alert").exists(), "it is said once").toBe(false);
  });

  it("keeps the certificate that there is, unless somebody wants another", async () => {
    let page = await open(runs({ certificate: BROUGHT }));
    expect(facts(page)[0]).toBe("Example Issuing CA");
    await page.press("Change…");
    page.server.answers[CHANGE] = runs({ certificate: BROUGHT });
    await page.press("Save");
    expect(sent(page)).toEqual({ https_enabled: "true" });
    await page.press("Change…");
    await page.app.get<HTMLInputElement>("input[value=made]").setValue();
    await page.press("Save");
    expect(sent(page), "one of the server’s own takes its place").toEqual({
      https_enabled: "true",
      https_certificate: "",
    });
    page.app.unmount();

    page = await open(runs(), { [CHANGE]: runs() });
    await page.press("Change…");
    await page.app.findAll<HTMLInputElement>(".nb-make [role=switch]")[0]!.setValue(true);
    await page.press("Save");
    expect(sent(page)).toEqual({ https_enabled: "true", https_certificate: "" });
  });

  it("says when its certificate runs out", async () => {
    const until = (day: number): Partial<Https> => ({
      certificate: { ...OWN, until: new Date(2000, 11, day, 23).toISOString() },
    });
    for (const [day, left] of [
      [20, "Dec 20, 2000 It has run out"],
      [29, "Dec 29, 2000 Only 1 more day"],
    ] as const) {
      const page = await open(runs(until(day)));
      expect(facts(page).at(-1)).toBe(left);
      page.app.unmount();
    }
  });

  it("has browsers sent there only from there", async () => {
    let page = await open(runs());
    await page.press("Change…");
    expect(page.app.find(".nb-make").text()).not.toContain("Send browsers here");
    page.app.unmount();

    at("https://netboot.example.net/settings/general");
    page = await open(runs());
    expect(tile(page).find("a").exists(), "it is open there already").toBe(false);
    await page.press("Change…");
    await page.app.findAll<HTMLInputElement>(".nb-make [role=switch]").at(-1)!.setValue(true);
    page.server.answers[CHANGE] = page.server.answers["GET /settings/https"] = runs({}, { https_redirect: "true" });
    await page.press("Save");
    expect(sent(page)).toEqual({ https_enabled: "true", https_redirect: "true" });
    expect(says(page)).toBe("At port 443 Browsers that come over plain HTTP are sent there");
    expect(leave, "nothing has changed about where it is").not.toHaveBeenCalled();

    await page.press("Change…");
    const why = "Open this page over HTTPS first, and turn it on there.";
    page.server.answers[CHANGE] = refuse(422, why, { fields: { https_redirect: why } });
    await page.press("Save");
    expect(page.app.get(".nb-make [role=alert]").text()).toBe(why);
  });

  it.each([
    { once: "is somewhere else", now: runs({ port: 8443 }), to: "https://netboot.example.net:8443" },
    { once: "shows another certificate", now: runs({ certificate: BROUGHT }), to: "https://netboot.example.net" },
    { once: "does not run", now: runs({ status: "failed", port: 0 }), to: "http://netboot.example.net:8080" },
  ])("takes a page along that came over it, once it $once", async ({ now, to }) => {
    at("https://netboot.example.net/settings/general");
    const page = await open(runs());
    await page.press("Change…");
    page.server.answers[CHANGE] = now;
    await page.press("Save");
    expect(leave).toHaveBeenCalledExactlyOnceWith(`${to}/settings/general`);
  });

  it("can be turned off again, which is asked about first", async () => {
    let page = await open(runs(), { [CHANGE]: https() });
    await page.press("Turn off…");
    expect(page.app.get(".nb-ask").text()).not.toContain("This page goes on at");
    await page.press("Turn it off");
    expect(sent(page)).toEqual({ https_enabled: "false" });
    expect(leave).not.toHaveBeenCalled();
    page.app.unmount();

    at("https://netboot.example.net/settings/general");
    page = await open(runs(), { [CHANGE]: https() });
    await page.press("Turn off…");
    expect(page.app.get(".nb-ask").text()).toContain("This page goes on at http://netboot.example.net:8080");
    await page.press("Turn it off");
    expect(leave).toHaveBeenCalledExactlyOnceWith("http://netboot.example.net:8080/settings/general");
  });

  it("says why it does not run, and is tried again", async () => {
    const why = "Something else on this server already uses port 443.";
    const page = await open(runs({ status: "failed", port: 0, why }), {
      "POST /settings/network-boot": { ...STATUS, https: { status: "listening", why: "" } },
    });
    expect(says(page)).toBe("It is not running These pages are there over plain HTTP only");
    const need = page.app.get(".nb-need");
    expect(plain(need.text())).toContain(`HTTPS is not running${why} They are there over plain HTTP`);
    page.server.answers["GET /settings/https"] = runs();
    await page.press("Try again");
    expect(page.app.find(".nb-need").exists()).toBe(false);
    expect(says(page)).toContain("At port 443");
  });

  it("knows a proxy that has it already", async () => {
    at("https://netboot.example.net/settings/general");
    expect(says(await open(https()))).toBe("A proxy has it This page came through one. Netboot itself has plain HTTP");
  });
});
