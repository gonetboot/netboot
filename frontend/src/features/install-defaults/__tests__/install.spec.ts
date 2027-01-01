// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, saves, signedIn, type Answer } from "@/__tests__/server";
import { useConnectionStore } from "@/stores/connection";
import { useToastsStore } from "@/stores/toasts";
import type { Values } from "@/utils/values";

const alice = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPk3vYdR6uCqzJt8sWb1XnEoGh5aLmTf7QyKiZx0U2Dc alice@laptop";
const deploy = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ8wq0Zb7mXhR4tVnQ2eLkYcGm5dPsUo1iWxTzB9Af3K";
const carla = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBtN7cVx2QmRzK4yWfHs9uLd3EgJpXa6ToiY8bCq5Z1M carla@laptop";

const SAVED: Values = {
  root_authorized_keys: `${alice}\n${deploy}`,
  windows_admin_password: "correct horse battery",
  timezone: "America/New_York",
  packages: "htop curl",
  filesystem: "xfs",
};
const KEPT = "Saved. Leave it empty to keep it";
const GET = "GET /settings/install";
const PATCH = "PATCH /settings/install";
const open = (variables: Values = SAVED, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/settings/install", { "GET /auth": signedIn({ role: "operator" }), [GET]: { variables }, ...more });

const keys = (page: Opened): string[] => page.app.findAll(".nb-row-words").map((one) => one.text());
const notes = (page: Opened): string[] => page.app.findAll(".alert").map((one) => one.text());
const wrong = (page: Opened): string[] => page.app.findAll(".invalid-feedback").map((one) => one.text());
const take = (page: Opened, which: string): Promise<void> =>
  page.app.get(`button[aria-label='Take ${which} away']`).trigger("click");

async function paste(page: Opened, text: string): Promise<void> {
  await page.press("Add a key");
  await page.fill("SSH public key", text);
}

describe("the install defaults", () => {
  it("are who can log in, where the machines are, and whatever else the answer files read", async () => {
    const page = await open();
    expect(page.app.get("h1").text()).toBe("Install defaults");
    expect(keys(page)).toEqual([
      "alice@laptopssh-ed25519 AAAAC3Nza…U2Dc",
      "A key without a namessh-ed25519 AAAAC3Nza…Af3K",
    ]);
    expect(page.field("Windows Administrator password")).toMatchObject({ value: "", placeholder: KEPT });
    expect(page.field("Root password").placeholder).toBe("");
    expect(page.field("Time zone").value).toBe("America/New_York");
    expect(page.app.findAll(".nb-pair input").map((one) => (one.element as HTMLInputElement).value)).toEqual([
      "packages",
      "filesystem",
    ]);
    expect(notes(page)).toEqual([]);
  });

  it("offer the time zones there are", async () => {
    const { app, field } = await open();
    const offered = app.findAll(`#${field("Time zone").getAttribute("list")} option`);
    const zones = offered.map((one) => one.attributes("value"));
    expect(zones).toEqual(expect.arrayContaining(["UTC", "Europe/Berlin"]));
    expect(new Set(zones).size).toBe(zones.length);
  });

  it("are saved together, and only what is another one now", async () => {
    const page = await open();
    await page.fill("Time zone", "Europe/Berlin");
    await page.fill("Time server", "10.20.0.53");
    await page.fill("Locale", "de_DE.UTF-8");
    await page.fill("Keyboard", "de");
    await page.fill("Windows time zone", "W. Europe Standard Time");
    await page.press("Take it away");
    await page.app.get(".nb-pair textarea").setValue("htop");
    await take(page, "filesystem");
    saves(page.server, "/settings/install", { variables: { timezone: "Europe/Berlin" } }); // whatever it is then
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(PATCH, {
      variables: {
        timezone: "Europe/Berlin",
        ntp_server: "10.20.0.53",
        locale: "de_DE.UTF-8",
        keymap: "de",
        windows_timezone: "W. Europe Standard Time",
        windows_admin_password: null,
        packages: "htop",
        filesystem: null,
      },
    });
    expect(useToastsStore().items.map((one) => one.words)).toEqual(["Saved."]);
    expect(page.app.find(".nb-save").exists()).toBe(false);
  });

  it("say nothing of what somebody else has added, changed or taken away meanwhile", async () => {
    const page = await open();
    await page.app.get(".nb-pair textarea").setValue("htop vim");
    await paste(page, carla);
    await page.press("Add it");
    const theirs = { root_authorized_keys: deploy, timezone: "UTC", packages: "htop curl", proxy: "http://10.20.0.9" };
    page.server.answers[GET] = { variables: theirs };
    useConnectionStore().returns++; // which has the page read them again
    await settled();
    expect(keys(page)).toEqual([expect.stringContaining("…Af3K"), expect.stringContaining("carla@laptop")]);
    saves(page.server, "/settings/install", { variables: {} }); // whatever it is then
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(PATCH, {
      variables: { root_authorized_keys: `${deploy}\n${carla}`, packages: "htop vim" },
    });
  });

  it("say at each field what is wrong with it", async () => {
    const page = await open();
    const fields = {
      timezone: "timezone is the name of a time zone, such as Europe/Berlin.",
      packages: "packages has a character in it that cannot be shown.",
    };
    page.server.answers[PATCH] = refuse(422, fields.timezone, { fields });
    await page.fill("Time zone", "Berlin time");
    await page.app.get(".nb-pair textarea").setValue("htop");
    await page.press("Save");
    expect(wrong(page)).toEqual([fields.packages, "This is the name of a time zone, such as Europe/Berlin."]);
    expect(page.field("Time zone").getAttribute("aria-invalid")).toBe("true");
  });
});

describe("who can log in", () => {
  it.each([
    [{}, "With neither a key nor a root password, a machine installs and nobody can log in to it."],
    [{ windows_admin_password: "correct horse" }, "a Linux machine installs and nobody can log in to it."],
  ])("may be nobody, which is said before a machine shows it", async (variables, words) => {
    const page = await open(variables);
    expect(notes(page)).toEqual([expect.stringContaining(words)]);
    await page.fill("Root password", "a lantern in the harbor");
    expect(notes(page)).toEqual([]);
  });

  it("is whoever has the root password, which is typed as it is and never shown again", async () => {
    const page = await open({});
    await page.fill("Root password", "a lantern in the harbor");
    const { classList } = page.field("Root password");
    expect(classList).toContain("nb-secret");
    await page.press("Show it");
    expect(classList).not.toContain("nb-secret");
    saves(page.server, "/settings/install", { variables: { root_password_crypted: "$6$salt$hash" } });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(PATCH, {
      variables: { root_password_crypted: "a lantern in the harbor" },
    });
    expect(page.field("Root password")).toMatchObject({ value: "", placeholder: KEPT });
    expect(classList).toContain("nb-secret");
    expect(notes(page)).toEqual([]);
  });

  it("follows from the keys, which are added and taken away", async () => {
    const page = await open();
    await paste(page, carla);
    expect(notes(page)).toEqual(["An ed25519 key, named carla@laptop."]);
    await page.press("Add it");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(keys(page).at(-1)).toBe("carla@laptopssh-ed25519 AAAAC3Nza…5Z1M");

    expect(page.app.text()).not.toContain("The ones that have it keep it.");
    await take(page, "this key");
    expect(page.app.text()).toContain("The ones that have it keep it.");
    expect(document.activeElement?.textContent?.trim()).toBe("Add a key");
    page.server.answers[PATCH] = { variables: SAVED };
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(PATCH, {
      variables: { root_authorized_keys: `${alice}\n${carla}` },
    });
  });

  it("begins with the first key", async () => {
    const page = await open({});
    await paste(page, `${carla}\n`);
    await page.press("Add it");
    expect(keys(page)).toEqual(["carla@laptopssh-ed25519 AAAAC3Nza…5Z1M"]);
    page.server.answers[PATCH] = refuse(422, "no", {
      fields: { root_authorized_keys: "root_authorized_keys is public SSH keys, one to a line." },
    });
    await page.press("Save");
    expect(wrong(page)).toEqual(["This is public SSH keys, one to a line."]);
  });

  it("can be several at once, of which those that are here already are left out", async () => {
    const page = await open({ root_authorized_keys: alice });
    await paste(page, [alice, deploy, carla, `${carla} again`].join("\n"));
    expect(notes(page)).toEqual(["2 keys: one without a name and carla@laptop. 2 more are there already."]);
    await page.press("Add them");
    expect(keys(page)).toHaveLength(3);
  });

  it("is not decided by what is no key", async () => {
    const page = await open({ root_authorized_keys: alice, root_password_crypted: "$6$salt$hash" });
    await page.press("Add a key");
    const area = page.field("SSH public key");
    await page.press("Add it");
    expect([wrong(page), document.activeElement === area]).toEqual([[], true]);

    await page.fill("SSH public key", `${carla}\n${deploy.slice(0, 60)}`);
    expect([wrong(page), notes(page)], "while it is written").toEqual([[], []]);
    await page.press("Add it");
    expect(wrong(page)[0]).toMatch(/^“ssh-ed25519 AAAAC3NzaC1lZDI1N…” is no public key, or its end is missing\. /);
    await page.fill("SSH public key", "carla");
    expect(wrong(page)).toEqual([]);
    await page.press("Add it");
    expect(wrong(page)[0]).toMatch(/^“carla” is no public key/);

    await page.fill("SSH public key", alice);
    await page.press("Add it");
    expect(wrong(page)).toEqual(["This key is there already."]);
    await page.fill("SSH public key", `${alice}\n${alice}`);
    await page.press("Add it");
    expect(wrong(page)).toEqual(["These keys are there already."]);
  });

  it("is told at once of a private key, which goes nowhere", async () => {
    const page = await open();
    await paste(page, "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\n-----END OPENSSH PRIVATE KEY-----");
    expect(wrong(page)[0]).toContain("This is a private key, which nobody else may ever have.");
    await page.press("Add it");
    expect(page.app.find("dialog").exists()).toBe(true);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(keys(page)).toHaveLength(2);
  });

  it("shows whatever else is among the keys as it is", async () => {
    const page = await open({ root_authorized_keys: "ssh-rsa-cert-v01@openssh.com AAAAHHNzaC1yc2E ben" });
    expect(keys(page)).toEqual(["A key without a namessh-rsa-cert-v01@openssh.com AAAAHHNzaC1yc2E ben"]);
  });
});
