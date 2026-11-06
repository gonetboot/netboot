// SPDX-License-Identifier: Apache-2.0

import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { effectScope, ref } from "vue";

import { settled } from "@/__tests__/app";
import { serve } from "@/__tests__/server";
import { MACHINES, machine, ROCKY, SERVERS, STORAGE, UPLINK, WEB, WEB01 } from "@/features/machines/__tests__/fleet";
import { useFree, type Wanted } from "@/features/machines/composables/useFree";
import { addressTaken, holding, usualFor } from "@/features/machines/taken";
import { useConnectionStore } from "@/stores/connection";

const NETWORKS = [UPLINK, SERVERS];

describe("an address", () => {
  it("is on the network that holds it", () => {
    expect(holding("192.0.2.2", NETWORKS)).toBe(UPLINK);
    expect([holding("172.16.0.9", NETWORKS), holding("10.20.0", NETWORKS), holding("", NETWORKS)]).toEqual([
      undefined,
      undefined,
      undefined,
    ]);
  });

  it("is somebody’s only as far as that is known here", () => {
    expect(addressTaken(WEB01.address, SERVERS, MACHINES)).toBe("web01 has this one.");
    expect(addressTaken(WEB01.address, SERVERS, []), "it was added a moment ago").toBe("");
    expect(addressTaken(WEB01.address, undefined, MACHINES)).toBe("");
  });

  it("is nobody’s where the network needs it itself", () => {
    const reserved = [
      ["10.20.0.0", "network"],
      ["10.20.0.1", "gateway"],
      ["10.20.0.53", "name_server"],
      ["10.20.0.5", "server"],
      ["10.20.0.255", "broadcast"],
    ] as const;
    const on = { ...SERVERS, addresses: reserved.map(([address, kind]) => ({ address, kind, machine_id: null })) };
    expect([
      ...reserved.map(([address]) => addressTaken(address, on, MACHINES)),
      addressTaken("10.20.0.2", on, []),
    ]).toEqual([
      "This is the network address of Servers.",
      "This is the gateway of Servers.",
      "", // it is nobody's to get, and can still be one of ours
      "Netboot itself has this one.",
      "This is the broadcast address of Servers.",
      "",
    ]);
  });

  it("is most likely wanted where the others of its group have theirs", () => {
    const more = ["192.0.2.2", "192.0.2.3", "172.16.0.9"].map((address, i) =>
      machine(`ceph1${i}`, STORAGE, ROCKY, "installed", { address }),
    );
    const all = [...MACHINES, machine("ceph20", STORAGE, ROCKY), ...more];
    expect(usualFor(WEB.id, NETWORKS, all)).toBe(SERVERS);
    expect(usualFor(STORAGE.id, NETWORKS, all), "three of them are on Servers").toBe(SERVERS);
    expect(usualFor(STORAGE.id, NETWORKS, more)).toBe(UPLINK);
    expect([usualFor(0, NETWORKS, all), usualFor(0, [UPLINK], all), usualFor(0, [], all)]).toEqual([
      undefined,
      UPLINK,
      undefined,
    ]);
  });
});

describe("the next free address", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("is of the network that is asked about now, and of none while none is", async () => {
    const server = serve({
      "GET /networks/1/free?count=1": { items: ["10.20.0.27"] },
      "GET /networks/2/free?count=1": { items: ["192.0.2.2"] },
    });
    const wanted = ref<Wanted | undefined>({ on: 1, count: 1 });
    const scope = effectScope();
    const free = scope.run(() => useFree(() => wanted.value))!;
    expect(free.value).toBeUndefined();
    await settled();
    expect(free.value).toEqual(["10.20.0.27"]);

    wanted.value = { on: 2, count: 1 };
    expect(free.value, "that of another network is not shown meanwhile").toBeUndefined();
    await settled();
    expect(free.value).toEqual(["192.0.2.2"]);

    wanted.value = undefined;
    useConnectionStore().returns++;
    await settled();
    expect(free.value).toBeUndefined();
    expect(server.asked).toHaveBeenCalledTimes(2);
    scope.stop();
  });
});
