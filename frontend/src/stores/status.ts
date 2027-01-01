// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, shallowRef } from "vue";

import { ApiError, call } from "@/api/http";
import type { DhcpMode, Service } from "@/api/types";
import type { Counted } from "@/content/menu";
import { useSessionStore, type Me } from "@/stores/session";
import { are, notRunning, type Failed, type Parts } from "@/utils/running";
import { count } from "@/utils/words";

// How many there are of everything, and whether what machines ask of this server runs. The menu says both beside every
// page, so the frame keeps this up to date.

export interface Listening extends Service {
  ports: number[];
}
export interface Status {
  me: Pick<Me, "id" | "role">; // who asked
  counts: Record<Counted, number>;
  http: Listening;
  https: Listening; // of these pages, and off unless somebody has turned it on
  tftp: Listening;
  dhcp: Listening & {
    mode: DhcpMode;
    addresses: number; // that it can give out
    in_use: number;
  };
  bootloaders: { all: number; missing: number }; // of those that a machine is sent first of all
}

// Something that is wrong with this server, and the page that says more and where somebody can do something about it.
export interface Alarm {
  words: string;
  to: string;
}

export const useStatusStore = defineStore("status", () => {
  const status = shallowRef<Status | null>(null); // until it was read once
  const failed = computed(() => (status.value ? notRunning(status.value) : []));
  // Without machines nothing misses the bootloaders yet. The overview says then that they are the first thing to get.
  const missing = computed(() => (status.value?.counts.machines ? status.value.bootloaders.missing : 0));

  const alarms = computed((): Alarm[] => {
    const all: Alarm[] = [];
    if (failed.value.length) all.push({ words: `${are(failed.value)} not running`, to: "overview" });
    if (missing.value)
      all.push({ words: `${count(missing.value, "bootloader is", "bootloaders are")} missing`, to: "media" });
    return all;
  });

  // read keeps what it knows when the server cannot say. The page beside the menu tells of that.
  //
  // It is also how a page finds out that it is somebody else's by now. Whoever has to choose a password first is not even told
  // how many machines there are.
  const session = useSessionStore();
  async function read(): Promise<void> {
    let now: Status;
    try {
      now = await call<Status>("GET", "/status");
    } catch (e) {
      if (e instanceof ApiError && e.code === "password_change_required") await session.lookElsewhere();
      return;
    }
    status.value = now;
    await session.check(now.me);
  }

  // tryAgain has whatever is meant to run and does not begin once more, and says what still does not. It is for admins.
  async function tryAgain(): Promise<Failed[]> {
    return notRunning(await call<Parts>("POST", "/settings/network-boot"));
  }

  return { status, failed, missing, alarms, read, tryAgain };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useStatusStore, import.meta.hot));
}
