// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { listed, step } from "@/features/ways/__tests__/ways";
import { apart, company, does, plain } from "@/features/ways/words";

describe("whom people sign in with", () => {
  it("is what the button says, without that they sign in", () => {
    const of = (name: string): string => company(listed("oidc", { name }));
    expect(of("Sign in with Example ID")).toBe("Example ID");
    expect(of("sign in with Example ID")).toBe("Example ID");
    expect(of("Example ID")).toBe("Example ID");
    expect(of("Company account: sign in with it")).toBe("Company account: sign in with it");
  });
});

describe("the address in what a step says", () => {
  it.each([
    ["reach", "Reached dc.example.net:636", ["Reached ", "dc.example.net:636", ""]],
    ["reach", "dc.example.net does not answer", ["", "dc.example.net", " does not answer"]],
    [
      "metadata",
      "id.example.net shows a certificate that is not trusted",
      ["", "id.example.net", " shows a certificate that is not trusted"],
    ],
    ["provider", "Found https://id.example.net/saml", ["Found ", "https://id.example.net/saml", ""]],
    ["metadata", "Read its metadata", ["Read its metadata", "", ""]],
    ["reach", "It does not take the bind account", ["It does not take the bind account", "", ""]],
    ["person", "Found Farah", ["Found Farah", "", ""]], // somebody is none
  ])("stands apart in %s: %s", (name, title, parts) => {
    expect(apart(step(name, "passed", title))).toEqual(parts);
  });

  it("is left out of what is said of the provider", () => {
    expect(does(step("reach", "failed", "id.example.net does not answer"))).toBe("does not answer");
    expect(does(step("discover", "failed", "It does not say how people sign in"))).toBe(
      "does not say how people sign in",
    );
  });
});

describe("an address that nothing is encrypted on the way to", () => {
  it("begins with http or ldap", () => {
    expect(["http://a", " LDAP://a", "https://a", "ldaps://a", "", "a.example.net", "ldapi://a"].filter(plain)).toEqual(
      ["http://a", " LDAP://a"],
    );
  });
});
