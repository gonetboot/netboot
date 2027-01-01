// SPDX-License-Identifier: Apache-2.0

import fs from "node:fs";

// Who vouches for people that have no password here: a directory, an OpenID Connect issuer and a SAML identity provider
// (testsupport/providers), which come with each server (server.mjs). This is what it has to be set up with for them.
export type Company = Record<"directory" | "oidc" | "saml", Record<string, string>>;

// Where that is written down for the server of a browser. The folder is emptied before each run.
export const companyOf = (browser: string): string => `test-results/company-${browser}.json`;

export const readCompany = (browser: string): Company =>
  JSON.parse(fs.readFileSync(companyOf(browser), "utf8")) as Company;
