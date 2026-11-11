// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Service } from "@/api/types";

// The server itself: how it is reached, what it writes down, what it runs on and what it has said. All of it is for admins.

export type Level = "debug" | "info" | "warn" | "error";

export interface GeneralSettings {
  public_url: string; // what machines are told to come back to, or nothing for the address each of them came to
  trusted_proxies: string; // with commas between them
  log_level: Level; // and worse
  log_requests: "true" | "false"; // whether the log has web requests in it
}

export interface General {
  settings: GeneralSettings;
  proxy: { address: string; for: string } | null; // one that this page came through, and that nobody trusts yet
  metrics: { token: boolean; made_at: string | null };
  server: {
    version: string;
    started_at: string;
    address: string;
    engine: string;
    database: string;
    files: string; // the folder with what machines fetch
    images: string; // and the one for images that somebody puts there by hand
  };
  disk: Disk | null; // that the files are on, where the server can ask
}

// How full a disk is, in bytes.
export interface Disk {
  all: number;
  free: number;
  media: number; // what the systems take that machines boot
}

export const getGeneral = (): Promise<General> => call("GET", "/settings/general");
export const changeGeneral = (changes: Partial<GeneralSettings>): Promise<General> =>
  call("PATCH", "/settings/general", changes);

// These pages over HTTPS, beside plain HTTP that machines and scripts go on with.
export interface Https extends Service {
  settings: HttpsSettings;
  certificate: Certificate | null; // which there is none of until it was on once
  port: number; // that it listens on, and 0 while it does not
}
export interface HttpsSettings {
  https_enabled: "true" | "false";
  https_addr: string; // nothing for port 443
  https_redirect: "true" | "false"; // whether browsers that come over plain HTTP are sent there
}
export interface Certificate {
  names: string[]; // and addresses, that it is for
  issuer: string; // nobody, for one that the server has made
  from: string;
  until: string;
  sha256: string;
}

// A certificate and its key are PEM. Without either the server makes one, and neither is ever sent back.
export type HttpsChanges = Partial<HttpsSettings & { https_certificate: string; https_private_key: string }>;

export const getHttps = (): Promise<Https> => call("GET", "/settings/https");
export const changeHttps = (changes: HttpsChanges): Promise<Https> => call("PATCH", "/settings/https", changes);

// The token for the metrics can be read only here, when it is made.
export const makeMetricsToken = (): Promise<{ token: string }> => call("POST", "/settings/metrics-token");
export const dropMetricsToken = (): Promise<void> => call("DELETE", "/settings/metrics-token");

export interface Line {
  id: number;
  at: string;
  level: Level;
  message: string;
  details: string; // as in machine=web-01
}

export interface Log {
  items: Line[]; // the newest first, and not all of them
  bad: number; // how many warnings and errors there are
}

export function getLog(look: { bad: boolean; boots: boolean; search: string; requests: boolean }): Promise<Log> {
  const asked = new URLSearchParams();
  if (look.bad) asked.set("level", "warn");
  if (look.boots) asked.set("boots", "true");
  if (look.search) asked.set("search", look.search);
  if (look.requests) asked.set("requests", "true");
  return call("GET", `/logs${asked.size ? `?${asked}` : ""}`);
}
