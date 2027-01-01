// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { General, Https } from "@/features/server-settings/api";
import { useToastsStore } from "@/stores/toasts";

beforeEach(() => void vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 31), toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const GENERAL: General = {
  settings: { public_url: "", trusted_proxies: "", log_level: "info", log_requests: "true" },
  proxy: null,
  metrics: { token: false, made_at: null },
  server: {
    version: "0.1.0",
    started_at: new Date(2000, 11, 23, 9, 0).toISOString(),
    address: "0.0.0.0:8080",
    engine: "PostgreSQL",
    database: "netboot",
    files: "/data",
    images: "/data/iso",
  },
  disk: { all: 1.9e12, free: 1.4e12, media: 7.6e9 },
};
const ASK = "GET /settings/general";
const HTTPS: Https = {
  settings: { https_enabled: "false", https_addr: "", https_redirect: "false" },
  certificate: null,
  status: "off",
  port: 0,
  why: "",
};
const open = (general: Partial<General> = {}, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/settings/general", {
    "GET /auth": signedIn(),
    [ASK]: { ...GENERAL, ...general },
    "GET /settings/https": HTTPS,
    ...more,
  });
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const facts = (page: Opened): string[] => page.app.findAll(".nb-facts dd").map((one) => plain(one.text()));
const said = (): string[] => useToastsStore().items.map((one) => one.words);

describe("the general settings", () => {
  it("say what the server runs on", async () => {
    const page = await open();
    expect(page.app.get("h1").text()).toBe("General");
    expect(facts(page)).toEqual(["0.1.0", "Today, 9:00 AM", "Port 8080", "PostgreSQL netboot", "/data", "/data/iso"]);
  });

  it("say how full its disk is, and what of that the media take", async () => {
    const page = await open();
    const disk = page.app.get(".card:has(.nb-disk)");
    expect(plain(disk.get("header").text())).toBe("This server’s disk1.4 TB free of 1.9 TB");
    expect(disk.findAll("li").map((one) => plain(one.text()))).toEqual([
      "7.6 GB media",
      "492 GB everything else on it",
      "1.4 TB free",
    ]);
    expect(disk.get(".nb-disk").attributes("aria-label")).toBe("7.6 GB of media, 492 GB of other files, 1.4 TB free");
    expect(disk.findAll(".nb-disk > i")).toHaveLength(3);
  });

  it("draw no part of the disk that nothing is on, and nothing of one that cannot be asked", async () => {
    const page = await open({ disk: { all: 1e12, free: 0, media: 1.2e12 } });
    expect(page.app.findAll(".nb-disk > i"), "what is counted while it changes can be more than there is").toHaveLength(
      1,
    );
    page.app.unmount();
    expect((await open({ disk: null })).app.find(".nb-disk").exists()).toBe(false);
  });

  it("say when it answers at one address only, and since which day it runs", async () => {
    const started_at = new Date(2000, 11, 22, 21, 5).toISOString();
    const page = await open({ server: { ...GENERAL.server, address: "[::1]:9000", started_at } });
    expect(facts(page).slice(1, 3)).toEqual(["Yesterday, 9:05 PM", "Port 9000 at [::1] only"]);
  });

  it("are saved together, as the server writes them", async () => {
    const settings = {
      public_url: "http://10.20.0.5:8080",
      trusted_proxies: "",
      log_level: "debug",
      log_requests: "false",
    };
    const page = await open({}, { "PATCH /settings/general": { ...GENERAL, settings } });
    await page.fill("Address machines are told", "http://10.20.0.5:8080/");
    await page.app.get("input[value=debug]").setValue();
    const requests = page.app.get<HTMLInputElement>("[role=switch]");
    expect(requests.element.checked).toBe(true);
    await requests.setValue(false);
    page.server.answers[ASK] = { ...GENERAL, settings };
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /settings/general", {
      public_url: "http://10.20.0.5:8080/",
      log_level: "debug",
      log_requests: "false",
    });
    expect(requests.element.checked).toBe(false);
    expect(page.field("Address machines are told").value).toBe("http://10.20.0.5:8080");
    expect(page.app.get("form .form-text a").text(), "where to go with HTTPS in front").toBe("a port of their own");
    expect(page.app.get("form .form-text a").attributes("href")).toBe("/settings/network-boot");
    expect(said()).toEqual(["Saved."]);
  });

  it("say at the field what cannot be read", async () => {
    const wrong = "proxy is neither an address nor a network, such as 10.20.0.2 or 10.20.0.0/16.";
    const page = await open(
      {},
      { "PATCH /settings/general": refuse(422, wrong, { fields: { trusted_proxies: wrong } }) },
    );
    await page.fill("Proxies in front of it", "proxy");
    await page.press("Save");
    expect(page.app.get(".invalid-feedback").text()).toBe(wrong);
    expect(document.activeElement).toBe(page.field("Proxies in front of it"));
  });
});

describe("a proxy that nobody trusts yet", () => {
  const proxy = { address: "10.20.0.2", for: "10.20.0.90" };

  it("is named, and can be added to the others", async () => {
    const page = await open({ proxy, settings: { ...GENERAL.settings, trusted_proxies: "10.0.0.1" } });
    expect(plain(page.app.get(".alert p").text())).toBe(
      "This page came through 10.20.0.2, which says it is for 10.20.0.90. If that is your proxy, trust it.",
    );
    await page.press("Trust 10.20.0.2");
    expect(page.field("Proxies in front of it").value).toBe("10.0.0.1, 10.20.0.2");
    expect(document.activeElement).toBe(page.field("Proxies in front of it"));
    expect(page.app.find(".alert").exists(), "it is in the field").toBe(false);
    expect(page.app.get(".nb-save p").text(), "and has to be saved").toBe("You changed 1 thing");
  });
});

describe("the metrics", () => {
  const tile = (page: Opened): string => plain(page.app.findAll(".card").at(-1)!.text());
  const MAKE = "POST /settings/metrics-token";
  const DROP = "DELETE /settings/metrics-token";

  it("get a token, which is shown once with what Prometheus needs", async () => {
    const page = await open({}, { [MAKE]: refuse(500, "The database does not answer.") });
    expect(tile(page)).toContain("Anybody who reaches this server can read them");
    await page.press("Ask for a token…");
    expect(page.app.get("dialog h2").text()).toBe("Ask for a token?");
    await page.press("Make it");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    page.server.answers[MAKE] = { token: "nbm_4cVt8LqXwR2z" };
    page.server.answers[ASK] = {
      ...GENERAL,
      metrics: { token: true, made_at: new Date(2000, 11, 23, 14, 31).toISOString() },
    };
    await page.press("Make it");
    expect(page.field("The token").value).toBe("nbm_4cVt8LqXwR2z");
    expect(page.app.findAll("dialog .nb-code li").map((line) => line.text())).toEqual([
      "- job_name: netboot",
      "authorization:",
      "credentials: nbm_4cVt8LqXwR2z",
      "static_configs:",
      `- targets: ["${location.host}"]`,
    ]);
    await page.press("I have copied it");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(tile(page)).toContain("It needs a tokenMade just now");
  });

  it("say that a new token ends the one before, and that Prometheus is told of https", async () => {
    vi.stubGlobal("location", { protocol: "https:", host: "netboot.example.net" });
    const made_at = new Date(2000, 11, 2).toISOString();
    const page = await open({ metrics: { token: true, made_at } }, { [MAKE]: { token: "nbm_new" } });
    expect(tile(page)).toContain("Made Dec 2");
    await page.press("Make a new one…");
    expect(page.app.get("dialog .nb-disc-bad + div").text()).toBe("The token there is stops workingAt once.");
    await page.press("Make it");
    expect(page.app.get("dialog .nb-code").text()).toContain("scheme: https");
  });

  it("can do without one again", async () => {
    const made_at = new Date(2000, 11, 2).toISOString();
    const page = await open({ metrics: { token: true, made_at } }, { [DROP]: undefined });
    await page.press("Do without one…");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
    await page.press("Do without one…");
    page.server.answers[ASK] = GENERAL;
    await page.press("Do without it");
    expect(page.server.asked).toHaveBeenCalledWith(DROP);
    expect(said()).toEqual(["The metrics can be read without a token."]);
    expect(tile(page)).toContain("Anybody who reaches this server can read them");
  });
});
