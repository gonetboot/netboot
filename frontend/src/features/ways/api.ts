// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { AnyRole } from "@/content/roles";

// How people can sign in here whose password is kept somewhere else. All of it is for admins.

export type Kind = "oidc" | "directory" | "saml";

// Step is one of the things that have to go well before somebody is in. It says how it went, or what it is about.
export interface Step {
  name: string;
  state: "passed" | "failed" | "not_reached";
  title: string;
  detail: string;
}

// Health is how a way does, by what came of it when the server last asked. It asks nobody while a way is off, and nobody
// all the time.
export interface Health {
  state: "off" | "waiting" | "working" | "failing";
  asked_at: string | null;
  since: string | null; // it has been like that
  asking: boolean; // so there is news in a moment
  steps: Step[]; // how far one comes with it while it fails
  says: string; // and what to look at
}

export interface Way {
  kind: Kind;
  on: boolean;
  set_up: boolean;
  name: string; // what its button says. A directory has none.
  health: Health;
}

// People is some of those who can sign in somehow: the first four by name, and how many there are.
export interface People {
  names: string[];
  total: number;
}

export interface Ways {
  kept_here: People;
  ways: (Way & { people: People })[];
  encrypted_with: string | null; // the file with the key of what is saved, once anything is
}

export const getWays = (): Promise<Ways> => call("GET", "/settings/sign-in");
// askAll has the server ask every provider whether it works, and waits for that.
export const askAll = (): Promise<Ways> => call("POST", "/settings/sign-in");

type Switch = "true" | "false";

// The settings are texts, by the names that their variables have in capitals. Of a secret the server only says whether one
// is saved. So it is null here until somebody types another, and empty when the saved one is to be taken away.

export interface DirectorySettings {
  directory_enabled: Switch;
  directory_url: string;
  directory_start_tls: Switch;
  directory_insecure_skip_verify: Switch;
  directory_ca_certificate: string;
  directory_bind_dn: string;
  directory_bind_password: string | null;
  directory_base_dn: string;
  directory_user_filter: string;
  directory_attr_username: string;
  directory_attr_email: string;
  directory_attr_full_name: string;
  directory_group_roles: string;
  directory_default_role: AnyRole;
  directory_timeout: string;
}

export interface OidcSettings {
  oidc_enabled: Switch;
  oidc_name: string;
  oidc_issuer: string;
  oidc_client_id: string;
  oidc_client_secret: string | null;
  oidc_redirect_url: string;
  oidc_scopes: string;
  oidc_username_claim: string;
  oidc_groups_claim: string;
  oidc_group_roles: string;
  oidc_default_role: AnyRole;
}

export interface SamlSettings {
  saml_enabled: Switch;
  saml_name: string;
  saml_metadata_url: string;
  saml_metadata_xml: string;
  saml_root_url: string;
  saml_entity_id: string;
  saml_attr_username: string;
  saml_attr_email: string;
  saml_attr_full_name: string;
  saml_attr_groups: string;
  saml_group_roles: string;
  saml_default_role: AnyRole;
}

// Certificate is what this server shows a SAML provider, to know its requests by.
export interface Certificate {
  from: string;
  until: string;
  sha256: string;
  pem: string;
}

// WayWith is a way with all that is set of it.
export interface WayWith<T extends object> extends Way {
  settings: T;
  fixed: Partial<Record<keyof T, string>>; // which variable sets it where the server starts
  secrets: Partial<Record<keyof T, boolean>>; // whether one is saved
  address: string; // of this server, as people reach it
  certificate: Certificate | null;
}
export type DirectoryWay = WayWith<DirectorySettings> & { kind: "directory" };
export type OidcWay = WayWith<OidcSettings> & { kind: "oidc" };
export type SamlWay = WayWith<SamlSettings> & { kind: "saml" };
export type AnyWay = DirectoryWay | OidcWay | SamlWay;

const at = (kind: Kind): string => `/settings/sign-in/${kind}`;

function whole(way: AnyWay): AnyWay {
  // A SAML provider sends people back to where whoever looks has reached this server, until somebody gives another address.
  // The server fills it in like that as well.
  if (way.kind === "saml")
    return { ...way, settings: { ...way.settings, saml_root_url: way.settings.saml_root_url || way.address } };
  const untouched = Object.fromEntries(Object.keys(way.secrets).map((name) => [name, null]));
  return { ...way, settings: { ...way.settings, ...untouched } } as AnyWay;
}

export const getWay = async (kind: Kind): Promise<AnyWay> => whole(await call<AnyWay>("GET", at(kind)));
export const changeWay = async (kind: Kind, changes: object): Promise<AnyWay> =>
  whole(await call<AnyWay>("PATCH", at(kind), changes));

// Tried is what came of trying a way out, which changes nothing.
export interface Tried {
  steps: Step[];
  good: boolean; // people would get in, or whoever was asked about
  says: string;
}

// Somebody is whom a directory is tried with. It can be tried without anybody as well.
export interface Somebody {
  username: string;
  password: string;
}

// tryWay goes by what is saved and by these changes.
export const tryWay = (kind: Kind, settings: object, somebody?: Somebody): Promise<Tried> =>
  call("POST", `${at(kind)}/try`, { settings, ...somebody });

// makeKey makes what this server signs with. It takes the place of the one that it names, and without a name it only makes
// the first one.
export const makeKey = (address: string, replaces?: string): Promise<AnyWay> =>
  call("POST", `${at("saml")}/key`, { address, replaces });

// metadataOf is where the file is that tells a SAML provider about this server.
export const metadataOf = (address: string, entity: string): string =>
  `/api/v1${at("saml")}/metadata?${new URLSearchParams({ address, entity_id: entity })}`;
