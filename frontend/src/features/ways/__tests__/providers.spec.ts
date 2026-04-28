// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Opened } from "@/__tests__/app";
import { refuse } from "@/__tests__/server";
import type { Tried } from "@/features/ways/api";
import {
  failing,
  NOW,
  openWay,
  pathOf,
  said,
  sent,
  SHA256,
  SILENT,
  step,
  texts,
  untouched,
  words,
} from "@/features/ways/__tests__/ways";

beforeEach(() => void vi.useFakeTimers({ now: NOW, toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const changesOf = (page: Opened, request: string): unknown =>
  page.server.asked.mock.calls.filter(([one]) => one === request).at(-1)?.[1];
const wrong = (page: Opened): string[] => texts(page, ".invalid-feedback");
const isOpen = (page: Opened): boolean => page.app.get<HTMLDetailsElement>("details").element.open;
const button = (page: Opened): string => words(page.app.get(".nb-seen-one").text());
const buttons = (page: Opened): string[] => texts(page, "button");

describe("OpenID Connect", () => {
  const OIDC = sent("oidc");
  const ASK = `GET ${pathOf("oidc")}`;
  const CHANGE = `PATCH ${pathOf("oidc")}`;
  const TRY = `POST ${pathOf("oidc")}/try`;

  it("is begun with what the provider has to be given", async () => {
    const page = await openWay(untouched("oidc"));
    expect(texts(page, ".nb-empty h1")).toEqual(["No provider yet"]);
    await page.press("Set it up");
    expect(page.field("Redirect URI").value).toBe("https://netboot.example.net/api/v1/sso/oidc/callback");
    expect(page.field("Redirect URI").readOnly).toBe(true);
    expect(button(page), "a button says something from the start").toBe("Single sign-on");
    expect(isOpen(page)).toBe(false);
    await page.fill("Issuer", "https://id.example.net");
    await page.fill("Client ID", "netboot");
    await page.fill("Client secret", "s3cret");
    await page.fill("What the button says", "Sign in with Example ID");
    expect(button(page), "and is seen as it will be").toBe("Sign in with Example ID");
    page.server.answers[ASK] = page.server.answers[CHANGE] = OIDC;
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({
      oidc_enabled: "true",
      oidc_issuer: "https://id.example.net",
      oidc_client_id: "netboot",
      oidc_client_secret: "s3cret",
      oidc_name: "Sign in with Example ID",
    });
    expect(texts(page, "h1")).toEqual(["OpenID ConnectWorking"]);
    expect(isOpen(page), "the address that was filled in is the usual one").toBe(false);
  });

  it("has the redirect address that is set, and shows that it was", async () => {
    const page = await openWay(
      sent("oidc", { oidc_redirect_url: "https://boot.example.net/api/v1/sso/oidc/callback" }),
    );
    expect(isOpen(page)).toBe(true);
    const [given, set] = page.app
      .findAll("label")
      .filter((one) => one.text() === "Redirect URI")
      .map((one) => document.getElementById(one.attributes("for")!) as HTMLInputElement);
    expect(given!.value).toBe("https://boot.example.net/api/v1/sso/oidc/callback");
    set!.value = "";
    set!.dispatchEvent(new Event("input"));
    await flushPromises();
    expect(given!.value, "without one it is the usual one").toBe(
      "https://netboot.example.net/api/v1/sso/oidc/callback",
    );
  });

  it("warns of what is not encrypted", async () => {
    const page = await openWay(
      sent(
        "oidc",
        {
          oidc_issuer: "http://id.example.net",
          oidc_redirect_url: "http://netboot.example.net/api/v1/sso/oidc/callback",
        },
        { address: "http://netboot.example.net" },
      ),
    );
    expect(texts(page, "main .alert")).toEqual([
      "Many providers send people back only to an address that begins with https://.",
      "Without https, somebody on the network could pose as your provider, and sign in as anybody.",
    ]);
  });

  it("is tried without anybody", async () => {
    const good: Tried = {
      good: true,
      says: "People would be sent there, and come back signed in.",
      steps: [
        step("reach", "passed", "Reached id.example.net"),
        step("discover", "passed", "It knows how people sign in", "https://id.example.net/oauth2/authorize"),
      ],
    };
    const page = await openWay(OIDC, { [TRY]: good });
    expect(page.app.text()).toContain("Nobody is signed in.");
    await page.fill("Issuer", "https://id.example.net/tenant");
    await page.press("Try it");
    expect(changesOf(page, TRY)).toEqual({ settings: { oidc_issuer: "https://id.example.net/tenant" } });
    expect(texts(page, ".nb-steps + [role=status]")).toEqual([good.says]);
    expect(page.app.text()).not.toContain("Nobody is signed in.");
  });

  it("says who does not answer by the name on its button", async () => {
    const page = await openWay(sent("oidc", {}, { health: SILENT }));
    expect(texts(page, ".nb-need :is(h2, p)")).toEqual([
      "Example ID does not answer",
      "Nobody can sign in with it since 2:20 PM. The accounts kept here still work, and whoever is signed in stays signed in.",
    ]);
    page.app.unmount();
    // Without a step that failed there is only that it does not work.
    const page2 = await openWay(sent("oidc", {}, { health: failing([]) }));
    expect(texts(page2, ".nb-need h2")).toEqual(["People can’t sign in with Example ID"]);
  });
});

describe("SAML", () => {
  const SAML = sent("saml");
  const ASK = `GET ${pathOf("saml")}`;
  const CHANGE = `PATCH ${pathOf("saml")}`;
  const KEY = `POST ${pathOf("saml")}/key`;
  const card = async (page: Opened, name: string): Promise<void> => {
    await page.app
      .findAll(".nb-choice")
      .find((one) => one.text().startsWith(name))!
      .get("input")
      .setValue();
  };

  it("has a certificate to give the provider before anything is saved", async () => {
    const page = await openWay(untouched("saml"));
    page.server.answers[KEY] = () => {
      page.server.answers[ASK] = untouched("saml", { certificate: SAML.certificate });
      return page.server.answers[ASK];
    };
    await page.press("Set it up");
    expect(changesOf(page, KEY)).toEqual({ address: "https://netboot.example.net" });
    expect(texts(page, "h1")).toEqual(["SAMLNot saved yet"]);
    expect(page.field("This server’s address").value).toBe("https://netboot.example.net");
    expect(page.app.find(".nb-save").exists(), "which is no change").toBe(false);
    expect(texts(page, ".nb-facts dd")[1]).toBe("Nov 28, 2010");
    expect(button(page)).toMatch(/^SAML/);
  });

  it("says why it could not be begun", async () => {
    const page = await openWay(untouched("saml"), { [KEY]: refuse(500, "The disk is full.") });
    await page.press("Set it up");
    expect(said()).toEqual([["That did not work.", "The disk is full."]]);
    expect(texts(page, ".nb-empty h1")).toEqual(["No provider yet"]);
    expect(buttons(page), "and it can be pressed again").toContain("Set it up");
  });

  it("works out what the provider is given from the address of this server", async () => {
    const page = await openWay(SAML);
    const given = (): string[] => [page.field("Single sign-on URL").value, page.field("Entity ID").value];
    const file = (): string | undefined => page.app.find("main a[download]").attributes("href");
    expect(given()).toEqual([
      "https://netboot.example.net/api/v1/sso/saml/callback",
      "https://netboot.example.net/api/v1/sso/saml/metadata",
    ]);
    expect(file()).toBe("/api/v1/settings/sign-in/saml/metadata?address=https%3A%2F%2Fnetboot.example.net&entity_id=");
    await page.fill("This server’s address", " https://boot.example.net/ ");
    expect(given()).toEqual([
      "https://boot.example.net/api/v1/sso/saml/callback",
      "https://boot.example.net/api/v1/sso/saml/metadata",
    ]);
    expect(file()).toContain("address=https%3A%2F%2Fboot.example.net&");
    await page.fill("This server’s address", "");
    expect(given()[0], "without one it is where this page was reached").toBe(
      "https://netboot.example.net/api/v1/sso/saml/callback",
    );
    await page.fill("This server’s address", "boot");
    expect(page.app.find("main a[download]").exists(), "there is no file for what is no address").toBe(false);
  });

  it("calls itself something else if it has to", async () => {
    const page = await openWay(sent("saml", { saml_entity_id: "netboot & co" }));
    expect(isOpen(page)).toBe(true);
    expect(page.field("Entity ID").value).toBe("netboot & co");
    expect(page.app.get("main a[download]").attributes("href")).toMatch(/&entity_id=netboot\+%26\+co$/);
  });

  it("has the metadata at an address or pasted, and one of them at a time", async () => {
    const page = await openWay(SAML);
    await card(page, "Pasted here");
    expect(page.field("Metadata").value).toBe("");
    await page.fill("Metadata", "<EntityDescriptor/>");
    await card(page, "At an address");
    expect(page.field("Metadata address").value, "it is there again").toBe("https://id.example.net/metadata");
    expect(page.app.find(".nb-save").exists(), "so nothing is changed").toBe(false);
    await card(page, "Pasted here");
    expect(page.field("Metadata").value).toBe("<EntityDescriptor/>");
    page.server.answers[ASK] = page.server.answers[CHANGE] = sent("saml", {
      saml_metadata_url: "",
      saml_metadata_xml: "<EntityDescriptor/>",
    });
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ saml_metadata_url: "", saml_metadata_xml: "<EntityDescriptor/>" });
    expect(page.field("Metadata").value).toBe("<EntityDescriptor/>");
  });

  it("has no address among what is pasted after an undo", async () => {
    const page = await openWay(SAML);
    await card(page, "Pasted here");
    await page.press("Undo");
    expect(page.field("Metadata address").value).toBe("https://id.example.net/metadata");
    await card(page, "Pasted here");
    expect(page.field("Metadata").value).toBe("");
  });

  it("says that metadata is needed wherever somebody looks for it", async () => {
    const page = await openWay(SAML);
    await card(page, "Pasted here");
    const why = "The provider’s metadata is needed, or the address where it is.";
    page.server.answers[CHANGE] = refuse(422, why, { fields: { saml_metadata_url: why } });
    await page.press("Save");
    expect(wrong(page)).toEqual([why]);
    expect(document.activeElement).toBe(page.field("Metadata"));
  });

  it("offers no choice where a variable has made it", async () => {
    const byAddress = await openWay(sent("saml", {}, { fixed: { saml_metadata_url: "SAML_METADATA_URL" } }));
    expect(byAddress.app.find(".nb-choice").exists()).toBe(false);
    expect(byAddress.field("Metadata address").disabled).toBe(true);
    byAddress.app.unmount();
    const pasted = await openWay(
      sent(
        "saml",
        { saml_metadata_url: "", saml_metadata_xml: "<EntityDescriptor/>" },
        { fixed: { saml_metadata_xml: "SAML_METADATA_XML" } },
      ),
    );
    expect(pasted.app.find(".nb-choice").exists()).toBe(false);
    expect(pasted.field("Metadata").disabled).toBe(true);
    expect(words(pasted.app.get("main").text())).toContain("Set by SAML_METADATA_XML where this server starts.");
  });

  it("warns of what is not encrypted", async () => {
    const page = await openWay(
      sent("saml", {
        saml_metadata_url: "http://id.example.net/metadata",
        saml_root_url: "http://netboot.example.net",
      }),
    );
    expect(texts(page, "main .alert")).toEqual([
      "Many providers send people back only to an address that begins with https://.",
      "Without https, somebody on the network could pose as your provider, and sign in as anybody.",
    ]);
  });

  it("knows what a step is about", async () => {
    const health = failing([
      step("metadata", "failed", "id.example.net shows a certificate that is not trusted", "x509: unknown authority"),
    ]);
    const page = await openWay(sent("saml", {}, { health }));
    expect(texts(page, ".nb-need h2")).toEqual(["Example ID shows a certificate that is not trusted"]);
    expect(texts(page, ".nb-steps code")).toEqual(["id.example.net"]);
  });

  describe("signs with a key", () => {
    it("whose certificate is there in words, and to copy", async () => {
      const copied = vi.fn(() => Promise.resolve());
      vi.stubGlobal("navigator", { clipboard: { writeText: copied } });
      const page = await openWay(SAML);
      expect(texts(page, ".nb-facts :is(dt, dd)")).toEqual([
        "Made",
        "Dec 1, 2000",
        "Good until",
        "Nov 28, 2010",
        "SHA-256",
        "7C:41:9A:E2:0B:…:5D",
      ]);
      expect(page.app.get(".nb-facts code").attributes("title")).toBe(SHA256);
      await page.press("Copy");
      expect(copied).toHaveBeenCalledWith(SAML.certificate!.pem);
    });

    it("that can be made anew by whoever has read what comes of it", async () => {
      const page = await openWay(SAML);
      await page.press("Make a new key…");
      expect(texts(page, "dialog h2")).toEqual(["Make a new key?"]);
      expect(texts(page, "dialog .nb-will b")).toEqual([
        "This server signs with a new key",
        "Your provider may refuse people",
        "The accounts kept here still work",
      ]);
      expect(document.activeElement?.textContent?.trim(), "Enter alone does nothing").toBe("Cancel");
      const made = { ...SAML.certificate!, sha256: SHA256.replace("7C", "AA") };
      page.server.answers[KEY] = () => (page.server.answers[ASK] = { ...SAML, certificate: made });
      await page.press("Make a new one");
      expect(changesOf(page, KEY)).toEqual({ address: "https://netboot.example.net", replaces: SHA256 });
      expect(said()).toEqual([["The new certificate is on the page, ready to copy."]]);
      expect(page.app.find("dialog").exists()).toBe(false);
      expect(texts(page, ".nb-facts code")).toEqual(["AA:41:9A:E2:0B:…:5D"]);
    });

    it("that stays when a new one could not be made, or nobody wants one", async () => {
      const why = "Somebody else has made a new key meanwhile.";
      const page = await openWay(SAML, { [KEY]: refuse(409, why) });
      await page.press("Make a new key…");
      await page.press("Make a new one");
      expect(texts(page, "dialog [role=alert]")).toEqual([why]);
      await page.press("Cancel");
      expect(page.app.find("dialog").exists()).toBe(false);
      expect(said()).toEqual([]);
      expect(texts(page, ".nb-facts code")).toEqual(["7C:41:9A:E2:0B:…:5D"]);
    });
  });
});
