// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import type { Opened } from "@/__tests__/app";
import { refuse } from "@/__tests__/server";
import type { Kind } from "@/features/ways/api";
import { openWay, pathOf, sent, words } from "@/features/ways/__tests__/ways";

// Which field is for which setting. A field that shows one and changes another would let the wrong people in.
const FIELDS: Record<Kind, Record<string, string>> = {
  directory: {
    directory_url: "Address",
    directory_base_dn: "Where to look for people",
    directory_bind_dn: "Bind account",
    directory_bind_password: "Its password",
    directory_default_role: "Everybody else",
    directory_user_filter: "How to find a person",
    directory_attr_username: "Username",
    directory_attr_email: "Email",
    directory_attr_full_name: "Full name",
    directory_timeout: "How long to wait",
    directory_ca_certificate: "Certificate authority",
  },
  oidc: {
    oidc_issuer: "Issuer",
    oidc_client_id: "Client ID",
    oidc_client_secret: "Client secret",
    oidc_name: "What the button says",
    oidc_default_role: "Everybody else",
    oidc_scopes: "Scopes",
    oidc_username_claim: "Username",
    oidc_groups_claim: "Groups",
    oidc_redirect_url: "Redirect URI",
  },
  saml: {
    saml_root_url: "This server’s address",
    saml_metadata_url: "Metadata address",
    saml_name: "What the button says",
    saml_default_role: "Everybody else",
    saml_attr_username: "Username",
    saml_attr_email: "Email",
    saml_attr_full_name: "Full name",
    saml_attr_groups: "Groups",
    saml_entity_id: "Entity ID",
  },
};
const TICKS = {
  directory_start_tls: "StartTLS",
  directory_insecure_skip_verify: "Do not check its certificate",
};

// What a provider is given can have the same name as what is set, and comes first.
function fieldOf(page: Opened, label: string): HTMLInputElement {
  const found = page.app.findAll("label").filter((one) => one.text().startsWith(label));
  return document.getElementById(found.at(-1)!.attributes("for")!) as HTMLInputElement;
}
async function set(field: HTMLInputElement, value: string): Promise<void> {
  field.value = value;
  field.dispatchEvent(new Event(field.tagName === "SELECT" ? "change" : "input"));
  await flushPromises();
}
const line = (field: HTMLInputElement): string =>
  words(document.getElementById(field.getAttribute("aria-describedby") ?? "")?.textContent ?? "");
const typed = (name: string): string => (name.endsWith("_role") ? "operator" : `typed for ${name}`);

describe.each(Object.keys(FIELDS) as Kind[])("each field of the settings of %s", (kind) => {
  const names = Object.keys(FIELDS[kind]);
  const all = (page: Opened): [string, HTMLInputElement][] =>
    names.map((name) => [name, fieldOf(page, FIELDS[kind][name]!)]);

  it("shows the setting that it is for", async () => {
    const page = await openWay(sent(kind, Object.fromEntries(names.map((name) => [name, typed(name)]))));
    for (const [name, field] of all(page)) {
      const secret = /password|secret/.test(name);
      expect(field.value, name).toBe(secret ? "" : typed(name));
      expect(page.app.html().includes(typed(name)) && secret, `${name} is nowhere`).toBe(false);
    }
  });

  it("changes that one", async () => {
    const page = await openWay(sent(kind));
    for (const [name, field] of all(page)) await set(field, typed(name));
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(
      `PATCH ${pathOf(kind)}`,
      Object.fromEntries(names.map((name) => [name, typed(name)])),
    );
  });

  it("says what is wrong with that one", async () => {
    const fields = Object.fromEntries(names.map((name) => [name, `${name} is wrong.`]));
    const page = await openWay(sent(kind), { [`PATCH ${pathOf(kind)}`]: refuse(422, "It is wrong.", { fields }) });
    await set(fieldOf(page, "Username"), "x");
    await page.press("Save");
    for (const [name, field] of all(page)) {
      expect(line(field)).toBe(`${name} is wrong.`);
      expect(field.getAttribute("aria-invalid"), name).toBe("true");
      expect(field.classList.contains("is-invalid"), name).toBe(true);
    }
  });

  it("is gone to when a trial is refused for it", async () => {
    const name = names[0]!;
    const page = await openWay(sent(kind), {
      [`POST ${pathOf(kind)}/try`]: refuse(422, "It is wrong.", { fields: { [name]: "It is wrong." } }),
    });
    await page.press("Try it");
    expect(document.activeElement).toBe(fieldOf(page, FIELDS[kind][name]!));
    expect(line(fieldOf(page, FIELDS[kind][name]!))).toBe("It is wrong.");
  });

  it("is beside the groups of the same way", async () => {
    const page = await openWay(sent(kind));
    const group = page.app.get<HTMLInputElement>(".nb-gives input").element;
    expect(group.getAttribute("aria-label")).toBe(kind === "directory" ? "The group’s distinguished name" : "Group");
    await set(group, "typed");
    const [, ...rest] = sent(kind).settings[`${kind}_group_roles`]!.split("\n");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(`PATCH ${pathOf(kind)}`, {
      [`${kind}_group_roles`]: ["typed=admin", ...rest].join("\n"),
    });
  });

  it("says which variable sets that one", async () => {
    const fixed = Object.fromEntries(names.map((name) => [name, name.toUpperCase()]));
    const page = await openWay(sent(kind, {}, { fixed }));
    for (const [name, field] of all(page)) {
      expect(line(field)).toBe(`Set by ${name.toUpperCase()} where this server starts.`);
      expect(field.disabled, name).toBe(true);
    }
  });
});

describe("each tick of the settings of a directory", () => {
  it.each(Object.entries(TICKS))("%s is what it says", async (name, label) => {
    const page = await openWay(sent("directory", { [name]: "true" }));
    const tick = fieldOf(page, label);
    expect(tick.checked).toBe(true);
    const others = Object.values(TICKS).filter((other) => other !== label);
    expect(others.map((other) => fieldOf(page, other).checked)).toEqual([false]);
    tick.checked = false;
    tick.dispatchEvent(new Event("change"));
    await flushPromises();
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(`PATCH ${pathOf("directory")}`, { [name]: "false" });
  });
});

describe("the switch", () => {
  it.each(Object.keys(FIELDS) as Kind[])("of %s is that of its own way, unless a variable is", async (kind) => {
    const page = await openWay(sent(kind));
    await page.app.get("[role=switch]").setValue(false);
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(`PATCH ${pathOf(kind)}`, { [`${kind}_enabled`]: "false" });
    page.app.unmount();
    const name = `${kind}_enabled`;
    const fixed = await openWay(sent(kind, {}, { fixed: { [name]: name.toUpperCase() } }));
    expect(fixed.app.get<HTMLInputElement>("[role=switch]").element.disabled).toBe(true);
    expect(words(fixed.app.get(".form-switch").text())).toBe(
      `OnSet by ${name.toUpperCase()} where this server starts.`,
    );
  });
});
