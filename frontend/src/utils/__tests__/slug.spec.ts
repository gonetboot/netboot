// SPDX-License-Identifier: Apache-2.0

import { expect, it } from "vitest";

import { slug } from "@/utils/slug";

// services/names of the server has the same table.
it.each([
  ["Debian 13", "debian-13"],
  ["debian-13-x86_64", "debian-13-x86_64"],
  ["VLAN 110", "vlan-110"],
  ["  Web  Server_01 ", "web-server_01"],
  ["web01.example.net", "web01.example.net"],
  ["10.20.0.0/24", "10.20.0.0-24"],
  ["../../etc/passwd", "etc-passwd"],
  ["..hidden", "hidden"],
  ["Café Bar", "caf-bar"],
  ["a--b", "a-b"],
  ["-x-", "x"],
  ["Windows Server 2025!", "windows-server-2025"],
  ["日本語", ""],
  ["!!!", ""],
  ["", ""],
])("%s goes by %s", (name, want) => {
  expect(slug(name)).toBe(want);
});
