// SPDX-License-Identifier: Apache-2.0

import { openApp, type Opened } from "@/__tests__/app";
import { signedIn, type Answer } from "@/__tests__/server";
import type { Health, Kind, People, Step, Ways } from "@/features/ways/api";
import { useToastsStore } from "@/stores/toasts";

// Ways to sign in as the server tells of them, for the tests of their pages. It is half past two there.

export const NOW = new Date(2000, 11, 23, 14, 31);
export const at = (hour: number, minute: number, day = 23): string =>
  new Date(2000, 11, day, hour, minute).toISOString();

export const WORKING: Health = {
  state: "working",
  asked_at: at(14, 26),
  since: at(9, 0),
  asking: false,
  steps: [],
  says: "",
};
export const OFF: Health = { ...WORKING, state: "off", asked_at: null, since: null };

export const step = (name: string, state: Step["state"], title: string, detail = ""): Step => ({
  name,
  state,
  title,
  detail,
});
// failing is one that comes as far as these steps, and has not come further since then.
export const failing = (steps: Step[], since = at(14, 20), says = ""): Health => ({
  ...WORKING,
  state: "failing",
  since,
  steps,
  says,
});
export const SILENT = failing(
  [
    step("reach", "failed", "id.example.net does not answer", "dial tcp 10.20.0.31:443: i/o timeout"),
    step("discover", "not_reached", "How people sign in"),
  ],
  at(14, 20),
  "Is the issuer right, and may this server reach port 443 there?",
);

type Listed = Ways["ways"][number];
export const peopled = (...names: string[]): People => ({ names, total: names.length });
export const listed = (kind: Kind, more: Partial<Listed> = {}): Listed => ({
  kind,
  on: true,
  set_up: true,
  name: kind === "directory" ? "" : "Sign in with Example ID",
  health: WORKING,
  people: peopled(),
  ...more,
});
export const off = (kind: Kind, more: Partial<Listed> = {}): Listed =>
  listed(kind, { on: false, set_up: false, name: kind === "saml" ? "SAML" : "", health: OFF, ...more });

const PEM = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n";
export const SHA256 = `7C:41:9A:E2:0B:${"00:".repeat(26)}5D`;

const SETTINGS: Record<Kind, Record<string, string>> = {
  directory: {
    directory_enabled: "true",
    directory_url: "ldaps://dc.example.net",
    directory_start_tls: "false",
    directory_insecure_skip_verify: "false",
    directory_ca_certificate: "",
    directory_bind_dn: "cn=netboot,ou=service,dc=example,dc=net",
    directory_base_dn: "ou=people,dc=example,dc=net",
    directory_user_filter: "",
    directory_attr_username: "",
    directory_attr_email: "",
    directory_attr_full_name: "",
    directory_group_roles: "cn=admins,dc=example,dc=net=admin\ncn=staff,dc=example,dc=net=viewer",
    directory_default_role: "",
    directory_timeout: "",
  },
  oidc: {
    oidc_enabled: "true",
    oidc_name: "Sign in with Example ID",
    oidc_issuer: "https://id.example.net",
    oidc_client_id: "netboot",
    oidc_redirect_url: "https://netboot.example.net/api/v1/sso/oidc/callback",
    oidc_ca_certificate: "",
    oidc_scopes: "",
    oidc_username_claim: "",
    oidc_groups_claim: "",
    oidc_group_roles: "netboot-admins=admin\nnetboot-operators=operator",
    oidc_default_role: "",
  },
  saml: {
    saml_enabled: "true",
    saml_name: "Sign in with Example ID",
    saml_metadata_url: "https://id.example.net/metadata",
    saml_metadata_xml: "",
    saml_ca_certificate: "",
    saml_root_url: "https://netboot.example.net",
    saml_entity_id: "",
    saml_attr_username: "",
    saml_attr_email: "",
    saml_attr_full_name: "",
    saml_attr_groups: "",
    saml_group_roles: "netboot-admins=admin",
    saml_default_role: "",
  },
};
const SECRETS: Record<Kind, Record<string, boolean>> = {
  directory: { directory_bind_password: true },
  oidc: { oidc_client_secret: true },
  saml: {},
};

export interface Sent {
  kind: Kind;
  on: boolean;
  set_up: boolean;
  name: string;
  health: Health;
  settings: Record<string, string>;
  secrets: Record<string, boolean>;
  address: string;
  certificate: { from: string; until: string; sha256: string; pem: string } | null;
}

// sent is all of a way as the server sends it, with these settings in place of some.
export function sent(kind: Kind, settings: Record<string, string> = {}, more: Partial<Sent> = {}): Sent {
  const { name, health } = listed(kind);
  return {
    kind,
    on: true,
    set_up: true,
    name,
    health,
    settings: { ...SETTINGS[kind], ...settings },
    secrets: SECRETS[kind],
    address: "https://netboot.example.net",
    certificate:
      kind === "saml" ? { from: at(9, 0, 1), until: "2010-11-28T09:00:00Z", sha256: SHA256, pem: PEM } : null,
    ...more,
  };
}

// untouched is one that nobody has set up.
export const untouched = (kind: Kind, more: Partial<Sent> = {}): Sent =>
  sent(
    kind,
    Object.fromEntries(
      Object.keys(SETTINGS[kind]).map((name) => [
        name,
        /_(enabled|start_tls|insecure_skip_verify)$/.test(name) ? "false" : "",
      ]),
    ),
    {
      on: false,
      set_up: false,
      health: OFF,
      secrets: Object.fromEntries(Object.keys(SECRETS[kind]).map((name) => [name, false])),
      certificate: null,
      ...more,
    },
  );

export const pathOf = (kind: Kind): string => `/settings/sign-in/${kind}`;
export const openWay = (way: Sent, answers: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(pathOf(way.kind), { "GET /auth": signedIn(), [`GET ${pathOf(way.kind)}`]: way, ...answers });

export const words = (some: string): string => some.replace(/\s+/g, " ").trim();
export const texts = (page: Opened, what: string): string[] => page.app.findAll(what).map((one) => words(one.text()));
export const said = (): (string | undefined)[][] =>
  useToastsStore().items.map(({ words: says, more }) => (more ? [says, more] : [says]));
