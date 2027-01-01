// SPDX-License-Identifier: Apache-2.0

import { mount, type DOMWrapper, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import type { AddressKind } from "@/api/types";
import AddressMap, { type Mapped } from "@/components/AddressMap.vue";

type One = Mapped["addresses"][number];
const has = (address: string, kind: AddressKind, id: number | null = null, name = ""): One => ({
  address,
  kind,
  machine_id: id,
  machine: id === null ? null : { id, name },
});
const SERVERS: Mapped = {
  name: "Servers",
  subnet: "10.20.0.0/24",
  range_from: "10.20.0.150",
  range_to: "10.20.0.199",
  addresses: [
    has("10.20.0.0", "network"),
    has("10.20.0.1", "gateway"),
    has("10.20.0.5", "server"),
    has("10.20.0.21", "machine", 1, "web01"),
    has("10.20.0.22", "machine", 2, "web02"),
    has("10.20.0.23", "machine", 2, "web02"),
    has("10.20.0.151", "lease"),
    has("10.20.0.152", "lease", 3, "web03"),
    has("10.20.0.158", "aside"),
    has("10.20.0.255", "broadcast"),
  ],
};
const CAMPUS: Mapped = {
  name: "Campus",
  subnet: "10.60.0.0/16",
  range_from: "10.60.128.0",
  range_to: "10.60.129.255",
  addresses: [
    has("10.60.0.0", "network"),
    has("10.60.0.1", "gateway"),
    ...Array.from({ length: 64 }, (_, i) => has(`10.60.1.${i}`, "machine", i, `desk${i}`)),
    has("10.60.128.7", "lease"),
    has("10.60.255.255", "broadcast"),
  ],
};

const draw = (of: Mapped, more: object = {}): VueWrapper =>
  mount(AddressMap, { props: { of, ...more }, attachTo: document.body });
const spots = (map: VueWrapper): DOMWrapper<HTMLElement>[] => map.findAll<HTMLElement>(".nb-map > .nb-spot");
const looks = (map: VueWrapper): Record<number, string> =>
  Object.fromEntries(
    spots(map).flatMap((spot, i) => {
      const look = spot.classes().filter((one) => !["nb-spot", "nb-spot-opens"].includes(one));
      return look.length ? [[i, look.map((one) => one.replace("nb-spot-", "")).join(" ")]] : [];
    }),
  );
const key = (map: VueWrapper): string[] => map.findAll(".nb-map-key li").map((one) => one.text().replace(/\s+/g, " "));
const label = (map: VueWrapper): string | undefined => map.get("[role=img]").attributes("aria-label");
const ring = (map: VueWrapper): string[] => map.get(".nb-map-key .nb-spot-me").classes();
const opened = (map: VueWrapper): string => map.get(".nb-map-open").text().replace(/\s+/g, " ");
async function pointAt(map: VueWrapper, i: number): Promise<string> {
  await spots(map)[i]!.trigger("mouseenter");
  return map.findAll(".nb-tell").map((one) =>
    one
      .html()
      .replace(/<[^>]*>/g, "|")
      .replace(/[|\s]*\|[|\s]*/g, "|"),
  )[0]!;
}

describe("the map of a network", () => {
  it("has a square for each address, and says what they are", () => {
    const map = draw(SERVERS);
    expect(spots(map)).toHaveLength(256);
    const {
      0: network,
      1: gateway,
      5: server,
      21: one,
      22: two,
      23: again,
      151: lease,
      152: ours,
      158: aside,
      255: broadcast,
      ...rest
    } = looks(map);
    expect([network, gateway, server, broadcast]).toEqual(["own", "own", "own", "own"]);
    expect([one, two, again, lease, ours, aside]).toEqual(["machine", "machine", "machine", "lease", "lease", "aside"]);
    expect(Object.keys(rest).map(Number)).toEqual(
      Array.from({ length: 50 }, (_, i) => 150 + i).filter((n) => ![151, 152, 158].includes(n)),
    );
    expect(new Set(Object.values(rest))).toEqual(new Set(["free"]));
    expect(key(map)).toEqual([
      "2 machines", // one of them has two addresses
      "2 given out by DHCP",
      "47 free to give out",
      "1 set aside",
      "4 reserved",
    ]);
    expect(label(map)).toBe("The addresses of Servers: 2 machines, 2 given out by DHCP");
    expect(map.findAll("button, a, [tabindex='0']"), "nothing of it is in the way of the keyboard").toHaveLength(0);
  });

  it("only counts what there can be", () => {
    const none = { range_from: "", range_to: "", addresses: [] };
    expect(key(draw({ ...SERVERS, ...none }))).toEqual(["0 machines"]);
    expect(label(draw({ ...SERVERS, addresses: [] }))).toBe("The addresses of Servers: 0 machines");
    const few = [has("10.20.0.5", "server"), has("10.20.0.21", "machine", 1), has("10.20.0.30", "lease")];
    expect(key(draw({ ...SERVERS, ...none, addresses: few }))).toEqual([
      "1 machine",
      "1 given out by DHCP", // from before that was switched off
      "1 reserved",
    ]);
  });

  it("says who has the address that is pointed at", async () => {
    const map = draw(SERVERS);
    expect(await pointAt(map, 21)).toBe("|web01|10.20.0.21|");
    expect(await pointAt(map, 1)).toBe("|Gateway|10.20.0.1|");
    expect(await pointAt(map, 5)).toBe("|This server|10.20.0.5|");
    expect(await pointAt(map, 151)).toBe("|Given out by DHCP|10.20.0.151|");
    expect(await pointAt(map, 158)).toBe("|Set aside|10.20.0.158|");
    expect(await pointAt(map, 100)).toBe("|Free|10.20.0.100|");
    expect(await pointAt(map, 0)).toBe("|Network address|10.20.0.0|");
    expect(await pointAt(map, 255)).toBe("|Broadcast address|10.20.0.255|");
    await map.get(".nb-map").trigger("mouseleave");
    expect(map.find(".nb-tell").exists()).toBe(false);
    const listed = draw({ ...SERVERS, addresses: [{ address: "10.20.0.21", kind: "machine", machine_id: 1 }] });
    expect(await pointAt(listed, 21), "its name is not always there").toBe("|A machine|10.20.0.21|");
  });

  it("says it within its edges", async () => {
    const map = draw(SERVERS);
    const place = async (i: number): Promise<string | undefined> => {
      await pointAt(map, i);
      return map.get(".nb-tell").classes()[1];
    };
    expect(await Promise.all([await place(37), await place(38), await place(57), await place(58)])).toEqual([
      "nb-tell-begin",
      undefined,
      undefined,
      "nb-tell-end",
    ]);
  });

  it("leads to a machine by its square, and to nothing by another", async () => {
    const map = draw(SERVERS);
    for (const i of [0, 1, 5, 21, 100, 151, 152, 158, 255]) await spots(map)[i]!.trigger("click");
    expect(map.emitted("machine")).toEqual([[{ id: 1, name: "web01" }], [{ id: 3, name: "web03" }]]);
  });

  it("is only a picture where all around it is pressed", async () => {
    const map = draw(SERVERS, { still: true });
    await spots(map)[21]!.trigger("mouseenter");
    await spots(map)[21]!.trigger("click");
    expect([map.find(".nb-tell").exists(), map.emitted("machine")]).toEqual([false, undefined]);
    const large = draw(CAMPUS, { still: true });
    await spots(large)[1]!.trigger("click");
    expect(large.find("button").exists()).toBe(false);
  });

  it("has the numbers of its rows where there is room for them", () => {
    const rows = (of: Mapped): string[] =>
      draw(of, { size: "lg" })
        .findAll(".nb-map-numbers span")
        .map((row) => row.text());
    expect(rows(SERVERS)).toEqual([".0", ".32", ".64", ".96", ".128", ".160", ".192", ".224"]);
    expect(rows({ ...SERVERS, subnet: "10.20.0.128/27" })).toEqual([".128"]);
    expect(rows(CAMPUS).slice(0, 3)).toEqual([".0.0", ".32.0", ".64.0"]);
  });

  it("is drawn before the network is written, and has no key in a window", () => {
    const map = draw(
      { name: "", subnet: "10.3", range_from: "", range_to: "", addresses: [has("", "gateway")] },
      { size: "sm" },
    );
    expect(spots(map)).toHaveLength(256);
    expect([looks(map), map.find(".nb-map-key").exists()]).toEqual([{}, false]);
  });

  it("can have another key", () => {
    const map = mount(AddressMap, { props: { of: SERVERS }, slots: { key: "<p>Nobody is on it yet.</p>" } });
    expect([map.find("ul").exists(), map.get("p").text()]).toEqual([false, "Nobody is on it yet."]);
  });
});

describe("the map of a large network", () => {
  it("has a square for so many addresses, bluer the more of them are in use", async () => {
    const map = draw(CAMPUS, { size: "lg" });
    expect(spots(map)).toHaveLength(256);
    expect(looks(map)).toEqual({ 0: "some", 1: "some", 128: "some", 129: "free", 255: "some" });
    expect([0, 1].map((i) => spots(map)[i]!.element.style.getPropertyValue("--nb-part"))).toEqual(["32", "63"]);
    expect(await pointAt(map, 1)).toBe("|64 of 256 in use|10.60.1.0 to 10.60.1.255|");
    expect(await pointAt(map, 2)).toBe("|None of 256 in use|10.60.2.0 to 10.60.2.255|");
    expect(key(map)).toEqual([
      "256 addresses a square, bluer the more of them are in use",
      "64 machines",
      "1 given out by DHCP",
      "511 free to give out",
      "3 reserved",
    ]);
  });

  it("shows the addresses of a square that is pressed, and all of them again", async () => {
    const map = draw(CAMPUS, { size: "lg" });
    await spots(map)[1]!.trigger("click");
    expect(opened(map)).toBe("Back 10.60.1.0 to 10.60.1.255");
    expect(Object.keys(looks(map))).toHaveLength(64);
    expect(await pointAt(map, 0), "only the first of all of them is reserved").toBe("|desk0|10.60.1.0|");
    expect(await pointAt(map, 255)).toBe("|Free|10.60.1.255|");
    await spots(map)[3]!.trigger("click");
    expect(map.emitted("machine")).toEqual([[{ id: 3, name: "desk3" }]]);
    map.get("button").element.focus();
    await map.get("button").trigger("click");
    expect([map.find(".nb-map-open").exists(), Object.keys(looks(map)).length]).toEqual([false, 5]);
    expect(document.activeElement, "the button is gone that had the keyboard").toBe(map.get("[role=img]").element);
  });

  it("goes down square by square, and closes them when it is another network", async () => {
    const map = draw({ ...CAMPUS, subnet: "10.0.0.0/8" });
    await spots(map)[60]!.trigger("click");
    expect(looks(map)).toEqual({ 0: "some", 1: "some", 128: "some", 129: "free", 255: "some" });
    await spots(map)[1]!.trigger("click");
    expect(opened(map)).toBe("Back 10.60.1.0 to 10.60.1.255");
    await map.get("button").trigger("click");
    expect(opened(map)).toBe("Back 10.60.0.0 to 10.60.255.255");
    await map.setProps({ of: SERVERS });
    expect([map.find(".nb-map-open").exists(), spots(map).length]).toEqual([false, 256]);
  });
});

describe("the map of the network that a machine is on", () => {
  it("has a ring at that machine, and counts the others", () => {
    const map = draw(SERVERS, { me: { id: 2, name: "web02" } });
    expect([looks(map)[21], looks(map)[22], looks(map)[23]]).toEqual(["machine", "machine me", "machine me"]);
    expect(key(map)).toEqual(["web02", "1 other machine", "2 given out by DHCP"]);
    expect(label(map)).toBe("The addresses of Servers: web02, 1 other machine, 2 given out by DHCP");
    expect(ring(map)).toContain("nb-spot-machine");
    expect(ring(draw(SERVERS, { me: { id: 3, name: "web03" } })), "it took its address from DHCP").toContain(
      "nb-spot-lease",
    );
    expect(key(draw(SERVERS, { me: { id: 3, name: "web03" } }))).toEqual([
      "web03",
      "2 other machines",
      "1 given out by DHCP",
    ]);
  });

  it("has it at the square that the machine is in where there are many", () => {
    const map = draw(CAMPUS, { me: { id: 5, name: "desk5" } });
    expect(looks(map)).toEqual({ 0: "some", 1: "some me", 128: "some", 129: "free", 255: "some" });
    expect(ring(map)).toContain("nb-spot-machine");
    expect(key(map)).toEqual([
      "256 addresses a square, bluer the more of them are in use",
      "desk5",
      "63 other machines",
      "1 given out by DHCP",
    ]);
  });

  it("only names it where it has no address there yet", () => {
    const map = draw({ ...SERVERS, addresses: SERVERS.addresses.slice(0, 6) }, { me: { id: 9, name: "web09" } });
    expect(map.find(".nb-spot-me").exists()).toBe(false);
    expect(key(map), "who else is there matters more than what could be given out").toEqual([
      "web09",
      "2 other machines",
    ]);
  });
});
