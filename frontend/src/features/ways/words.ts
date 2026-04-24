// SPDX-License-Identifier: Apache-2.0

import type { Kind, Step, Way } from "@/features/ways/api";

export interface WayWords {
  name: string;
  icon: string;
  colour: string;
  about: string; // on its page
  has: string; // in the list, while it is on
  offers: string; // and while it is not
  none: string; // the title of its page while nobody has set it up
  takes: string; // and what that takes
}

export const WAYS: Record<Kind, WayWords> = {
  oidc: {
    name: "OpenID Connect",
    icon: "box-arrow-in-right",
    colour: "teal",
    about: "A button on the sign-in page that sends people to your provider.",
    has: "A button on the sign-in page.",
    offers: "A button on the sign-in page, for Entra ID, Okta, Google, Keycloak and the like.",
    none: "No provider yet",
    takes:
      "For Entra ID, Okta, Google, Keycloak and the like. You register Netboot there as a web application, and it gives you a client ID and a secret.",
  },
  directory: {
    name: "LDAP or Active Directory",
    icon: "building",
    colour: "navy",
    about: "People use their directory password on the ordinary sign-in form.",
    has: "People use their directory password on the ordinary form.",
    offers: "People use their directory password on the ordinary form.",
    none: "Nobody signs in from a directory yet",
    takes:
      "People use their directory password on the ordinary sign-in form. You need its address, an account that may look people up, and the groups that may use Netboot.",
  },
  saml: {
    name: "SAML",
    icon: "file-earmark-lock",
    colour: "violet",
    about: "A button on the sign-in page that sends people to your identity provider.",
    has: "A button on the sign-in page.",
    offers: "A button too, for a provider that offers only this.",
    none: "No provider yet",
    takes:
      "For an identity provider that offers only SAML. Where yours offers OpenID Connect as well, that is the simpler of the two.",
  },
};

// What the button says of a provider that nobody has given another name.
export const PLAIN = { oidc: "Single sign-on", saml: "SAML" };

// company is whom people sign in with, by what the button says: Sign in with Example ID.
export const company = (way: Way): string => way.name.replace(/^sign in with /i, "");

// Three words of which the one in the middle is an address, and stands apart from the others.
export type Apart = [before: string, address: string, after: string];

// apart finds the address of the provider in what a step says.
export function apart({ name, title }: Step): Apart {
  const [, before = "", address = "", after = ""] =
    (["reach", "metadata", "provider"].includes(name) &&
      /^(Reached |Found |)(\S+)( (?:does not|shows) .+|)$/.exec(title)) ||
    [];
  return address && address !== "It" ? [before, address, after] : [title, "", ""];
}

// failed is the step that a way does not get past.
export const failed = (way: Way): Step | undefined => way.health.steps.find(({ state }) => state === "failed");

// does is what a provider does wrong, without whom that is said of: does not answer.
export const does = ({ title }: Step): string => title.slice(title.indexOf(" ") + 1);
export const SILENT = "does not answer";

// plain is so for an address that nothing is encrypted on the way to.
export const plain = (address: string): boolean => /^(http|ldap):\/\//i.test(address.trim());
