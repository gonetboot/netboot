// SPDX-License-Identifier: Apache-2.0

import { expect, it } from "vitest";

import { pathOf, slug } from "@/utils/slug";

// services/names of the server has the same tables.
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

it.each([
  ["web01", "web01"],
  ["WEB01.Example.NET", "web01.example.net"],
  ["Debian 13, my way", "debian-13-my-way"],
  ["Debian 13 (Trixie)", "debian-13-trixie"],
  ["10.20.0.0/24", "10.20.0.0-24"],
  ["rack_4 - top", "rack_4-top"],
  ["../../etc/passwd", "etc-passwd"],
  ["Büro", "büro"],
  ["Κεντρικός", "κεντρικός"],
  ["サーバー 2", "サーバー-2"],
  ["हिन्दी", "हिन्दी"],
  ["Rack №2", "rack-2"],
  ["!!!", "-"], // an address cannot have nothing there
])("the page of %s is at %s", (name, want) => {
  expect(pathOf(name)).toBe(want);
});
