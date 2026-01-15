// SPDX-License-Identifier: Apache-2.0

// Where the password of an account is kept, and so who lets its person in.
export type Source = "local" | "directory" | "oidc" | "saml";

export const SOURCES: Record<Source, string> = {
  local: "A password kept here",
  directory: "The directory",
  oidc: "OpenID Connect",
  saml: "SAML",
};
