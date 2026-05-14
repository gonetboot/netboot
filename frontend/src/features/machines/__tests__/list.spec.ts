// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { FLEET, SERVERS, UPLINK, WEB01, WEB02 } from "@/features/machines/__tests__/fleet";
import { readList, refusedIn, type Line } from "@/features/machines/list";

const GATEWAY = { ...SERVERS.addresses[0]!, address: SERVERS.gateway, kind: "gateway" as const, machine_id: null };
const NETWORKS = [{ ...SERVERS, addresses: [GATEWAY, ...SERVERS.addresses] }, UPLINK];

const read = (...lines: string[]): Line[] => readList(lines.join("\n"), FLEET, NETWORKS);
const wrong = (...lines: string[]): string[] => read(...lines).map((line) => line.wrong);
const parts = (line: string): string[] => read(line).flatMap(({ name, mac, address }) => [name, mac, address]);

const MAC = "52:54:00:4a:19:01";

describe("a line of a list", () => {
  it.each([
    ["by spaces", `node1 ${MAC} 10.20.0.101`],
    ["by tabs", `node1\t${MAC}\t10.20.0.101\r`],
    ["by commas", `node1,${MAC},10.20.0.101,`],
    ["by semicolons, in quotes", `"node1";"${MAC}";"10.20.0.101"`],
    ["with the MAC before the name", `  ${MAC}  node1  10.20.0.101`],
    ["with the address first", `10.20.0.101 node1 ${MAC}`],
  ])("may have its parts %s", (_, line) => {
    expect(parts(line)).toEqual(["node1", MAC, "10.20.0.101"]);
    expect(wrong(line)).toEqual([""]);
  });

  it("may have no address, a name of some words, and a MAC in any way that one is written", () => {
    expect(parts(`node1 ${MAC}`)).toEqual(["node1", MAC, ""]);
    expect(parts("Rack 3 node 1\t52-54-00-4A-19-01")).toEqual(["Rack 3 node 1", "52-54-00-4A-19-01", ""]);
    expect(parts("node1 5254.004a.1901")).toEqual(["node1", "5254.004a.1901", ""]);
    expect(parts("node1 5254004a1901")).toEqual(["node1", "5254004a1901", ""]);
  });

  it("has a name that looks like a MAC without its colons, if there is another one", () => {
    expect(parts(`5254004a1801 ${MAC}`)).toEqual(["5254004a1801", MAC, ""]);
    expect(parts("5254004a1801 5254004a1901")).toEqual(["5254004a1801", "5254004a1901", ""]);
    expect(parts("5254004a1901")).toEqual(["", "5254004a1901", ""]);
  });

  it("is left out when there is nothing on it, or when it says what is on the others", () => {
    const lines = read("Name,MAC address,IP address", "", `node1,${MAC}`, "   ", "node2,52:54:00:4a:19:02");
    expect(lines.map(({ at, name, wrong }) => [at, name, wrong])).toEqual([
      [3, "node1", ""],
      [5, "node2", ""],
    ]);
    expect(read()).toEqual([]);
  });
});

describe("what is wrong with a line", () => {
  it("is what it has not, or what can’t be read", () => {
    expect(wrong(MAC, "node1", "node1 52:54:00:4a:19", "node2 52:54:00:4a:19:0g")).toEqual([
      "It needs a name.",
      "It has no MAC.",
      "node1 is in this list twice.",
      "A MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b.",
    ]);
    expect(wrong("node1 52-54-00-4a-19")).toEqual(["A MAC has six parts, and this has five."]);
    expect(wrong(`node1 ${MAC} 10.20.0.300`, "node2 52:54:00:4a:19:02 10.20.0")).toEqual([
      "An address is four numbers up to 255, such as 10.20.0.21.",
      "An address is four numbers up to 255, such as 10.20.0.21.",
    ]);
    expect(wrong(`node1 ${MAC} 10.20.0.101 Dell R640`)).toEqual(["Neither a MAC nor an address: Dell R640."]);
  });

  it("is what a machine has already, or Netboot itself", () => {
    const [first, second, third] = ["52:54:00:4a:19:01", "52:54:00:4a:19:02", "52:54:00:4a:19:03"];
    expect(
      wrong(
        `WEB01 ${first}`,
        `node2 ${WEB01.mac}`,
        `node3 ${third} ${WEB02.address}`,
        `node4 ${second} ${SERVERS.gateway}`,
      ),
    ).toEqual([
      "web01 is already a machine, in Web servers.",
      "web01 has this MAC.",
      "web02 has this address.",
      "This address is the gateway of Servers.",
    ]);
  });

  it("is what a line before it has", () => {
    expect(
      wrong(
        `node1 ${MAC} 10.20.0.101`,
        `NODE1 52:54:00:4a:19:02`,
        `node3 5254.004a.1901`,
        `node4 52:54:00:4a:19:04 10.20.0.101`,
        `node5 52:54:00:4a:19:05`,
      ),
    ).toEqual(["", "NODE1 is in this list twice.", "node1 has this MAC.", "node1 has this address.", ""]);
  });
});

describe("what the server refused of a list", () => {
  it("is said at the lines as they were sent", () => {
    const sent = read(`node1 ${MAC}`, "", "node2 52:54:00:4a:19:02 10.20.0.102", "node3 52:54:00:4a:19:03");
    expect(
      refusedIn(sent, {
        "machines.0.name": "Node 1 calls itself node1 already.",
        "machines.1.interfaces.0.address": "Netboot itself has this one.",
        "machines.2.interfaces.0.mac": "ceph02 has this one.",
        "machines.2.group_id": "This group is not here.",
        "machines.7.name": "There is no such line.",
        machines: "1000 machines can be added at a time.",
      }),
    ).toEqual({
      [sent[0]!.text]: "Node 1 calls itself node1 already.",
      [sent[1]!.text]: "Netboot itself has this address.",
      [sent[2]!.text]: "ceph02 has this MAC.",
    });
  });
});
