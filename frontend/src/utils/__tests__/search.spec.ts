// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import type { Best, Found } from "@/api/search";
import { SETTINGS, type Part } from "@/content/menu";
import { marked, partsOf } from "@/utils/search";

const none = { count: 0, items: [] };
const NOTHING: Found = {
  machines: none,
  groups: none,
  networks: none,
  boot_entries: none,
  templates: none,
  snippets: none,
};
const some = <T>(...items: T[]): Best<T> => ({ count: items.length, items });
const PAGES: Part[] = SETTINGS.flatMap(({ parts }) => parts);

describe("what was found", () => {
  it("stands in parts, in the order of the menu, and leaves out where there is nothing", () => {
    const found: Found = {
      machines: some({
        ...machineOf("sensor01", "installing", { id: 7, minutes_left: 3 }),
        mac: "",
        address: "10.20.0.21",
      }),
      groups: some({ id: 1, name: "Servers", count: 6, machines: [machineOf("web01")] }),
      networks: some({ id: 2, name: "Servers", subnet: "10.20.0.0/24" }),
      boot_entries: some({ id: 3, name: "Windows Server 2025", icon: "windows", method: "wimboot" }),
      templates: some(
        { id: 4, name: "servers-preseed", format: "preseed", system: "debian" },
        { id: 5, name: "serial-console", format: "other", system: "" },
      ),
      snippets: some({ id: 6, name: "server-keys", format: "any" }),
    };
    const parts = partsOf(found, PAGES, "SE");
    expect(parts.map(({ title, count }) => [title, count])).toEqual([
      ["Machines", 1],
      ["Groups", 1],
      ["Networks", 1],
      ["Boot entries", 1],
      ["Templates", 2],
      ["Snippets", 1],
      ["Settings", 2],
    ]);
    expect(parts.flatMap(({ hits }) => hits.map(({ to, name, about, state }) => [to, name, about, state]))).toEqual([
      [{ name: "machine", params: { name: "sensor01" } }, "sensor01", "Debian 13, 10.20.0.21", "3 min left"],
      [{ name: "group", params: { name: "servers" } }, "Servers", "6 machines", undefined],
      [{ name: "network", params: { name: "servers" } }, "Servers", "10.20.0.0/24", undefined],
      [{ name: "boot-entry", params: { name: "windows-server-2025" } }, "Windows Server 2025", "Windows PE", undefined],
      [{ name: "template", params: { name: "servers-preseed" } }, "servers-preseed", "Preseed, for Debian", undefined],
      [{ name: "template", params: { name: "serial-console" } }, "serial-console", "Plain text", undefined],
      [{ name: "snippet", params: { name: "server-keys" } }, "server-keys", "Any format", undefined],
      [{ name: "settings-sessions" }, "Sessions", "Settings", undefined],
      [{ name: "settings-users" }, "Users", "Settings", undefined],
    ]);
    expect(partsOf(NOTHING, PAGES, "wbe01")).toEqual([]);
  });

  it("draws a file with whoever reads it, as long as nobody can say what it installs", () => {
    const found: Found = {
      ...NOTHING,
      templates: some(
        { id: 4, name: "servers", format: "kickstart", system: "rocky" },
        { id: 5, name: "server", format: "kickstart", system: "" },
      ),
    };
    const [part] = partsOf(found, [], "serv");
    expect(part!.hits.map(({ picture }) => picture)).toEqual([{ sheet: "rocky" }, { sheet: "rhel" }]);
  });

  it("says of a machine what it was found by", () => {
    const about = (more: object): string =>
      partsOf({ ...NOTHING, machines: some({ ...machineOf("web01"), mac: "", address: "", ...more }) }, [], "x")[0]!
        .hits[0]!.about;
    expect(about({ address: "10.20.0.21" })).toBe("Debian 13, 10.20.0.21");
    expect(about({ address: "10.20.0.21", mac: "9c:6b:00:1e:42:a7" })).toBe("Debian 13, 9c:6b:00:1e:42:a7");
    expect(about({ system: "" })).toBe("Nothing to boot yet");
  });

  it("says how many more there are, and leads to all of them", () => {
    const machines = Array.from({ length: 5 }, (_, i) => ({
      ...machineOf(`web0${i}`, "installed", { id: i }),
      mac: "",
      address: "",
    }));
    const [part] = partsOf({ ...NOTHING, machines: { count: 1205, items: machines } }, [], "web");
    expect(part!.hits).toHaveLength(6);
    expect(part!.hits.at(-1)).toEqual({ key: "machines-more", to: { name: "machines" }, about: "and 1,200 more" });
    const snippets = {
      count: 6,
      items: [1, 2, 3, 4, 5].map((id) => ({ id, name: `disk-${id}`, format: "any" as const })),
    };
    expect(partsOf({ ...NOTHING, snippets }, [], "disk")[0]!.hits.at(-1)).toEqual({
      key: "snippets-more",
      to: { name: "templates", query: { show: "snippets" } },
      about: "and 1 more",
    });
    const settings = partsOf(NOTHING, PAGES, "e")[0]!;
    expect(settings.hits).toHaveLength(6);
    expect(settings.hits.at(-1)!.about).toBe(`and ${settings.count - 5} more`);
  });
});

describe("what was looked for", () => {
  it.each([
    ["web01", "WEB", ["", "web", "01"]],
    ["Web servers", "serv", ["Web ", "serv", "ers"]],
    ["Debian 13, 10.20.0.21", "0.21", ["Debian 13, 10.20.", "0.21", ""]],
    ["Storage", "rack 3", ["Storage", "", ""]],
    ["Storage", "", ["", "", "Storage"]],
  ])("is marked in %s where it says %s", (text, words, pieces) => {
    expect(marked(text, words)).toEqual(pieces);
  });

  it.each(["1e:42:a7", "1e42a7", "1E-42-A7", "1e42.a7"])("is marked in a MAC however that is written: %s", (words) => {
    expect(marked("Debian 13, 9c:6b:00:1e:42:a7", words)).toEqual(["Debian 13, 9c:6b:00:", "1e:42:a7", ""]);
  });
});
