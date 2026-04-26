// SPDX-License-Identifier: Apache-2.0

// Where the password of an account is kept, and so who lets its person in. This is how a sentence has them.
export type Source = "local" | "directory" | "oidc" | "saml";

export const SOURCES: Record<Source, string> = {
  local: "a password kept here",
  directory: "the directory",
  oidc: "OpenID Connect",
  saml: "SAML",
};
