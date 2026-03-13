// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { about, begins, readKeys } from "@/features/install-defaults/keys";

const ED = "AAAAC3NzaC1lZDI1NTE5AAAAIJ8wq0Zb7mXhR4tVnQ2eLkYcGm5dPsUo1iWxTzB9Af3K";

describe("SSH public keys", () => {
  it("are read as they are in a file, whatever is around them", () => {
    const [carla, nobody, ...more] = readKeys(`\n  ssh-ed25519 ${ED} carla@laptop \r\nssh-ed25519   ${ED}\n`);
    expect(carla).toEqual({
      line: `ssh-ed25519 ${ED} carla@laptop`,
      kind: "ssh-ed25519",
      key: ED,
      name: "carla@laptop",
    });
    expect(nobody).toEqual({ line: `ssh-ed25519   ${ED}`, kind: "ssh-ed25519", key: ED, name: "" });
    expect(more).toEqual([]);
    expect(begins(carla!)).toBe("AAAAC3Nza…Af3K");
    const [limited] = readKeys(`from="10.0.0.0/8",command="echo hi" ssh-ed25519 ${ED} Carla’s other laptop`);
    expect(limited).toMatchObject({ kind: "ssh-ed25519", key: ED, name: "Carla’s other laptop" });
  });

  it.each([
    ["one that is only named", "ssh-ed25519 carla@laptop"],
    ["a name alone", "carla@laptop"],
    ["one of which the end is missing", `ssh-ed25519 ${ED.slice(0, 40)}`],
    ["one that is cut in the middle of a byte", `ssh-ed25519 ${ED.slice(0, 41)}`],
    ["one that ends after how long the next part is", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIA=="],
    ["one with too little in it", "ssh-ed25519 AAAA"],
    ["one of another kind than it says", `ssh-rsa ${ED} carla@laptop`],
  ])("are told from %s", (_, line) => {
    expect(readKeys(line)).toEqual([{ line, kind: "", key: "", name: "" }]);
  });

  it.each([
    ["ssh-ed25519", "carla@laptop", "An ed25519 key, named carla@laptop."],
    ["ssh-rsa", "", "An RSA key without a name."],
    ["ecdsa-sha2-nistp256", "", "An ECDSA key without a name."],
    ["sk-ssh-ed25519@openssh.com", "yubikey", "An ed25519 key, named yubikey."],
    ["ssh-dss", "old", "A key, named old."],
  ])("are said in words: %s", (kind, name, words) => {
    expect(about({ line: "", kind, key: ED, name })).toBe(words);
  });
});
