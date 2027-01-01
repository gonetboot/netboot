// SPDX-License-Identifier: Apache-2.0

import type { RouteLocationRaw } from "vue-router";

import type { Role } from "@/content/roles";
import type { Bootloaders, System } from "@/features/media/api";
import type { Overview } from "@/features/overview/api";
import type { Status } from "@/stores/status";
import { count, some } from "@/utils/words";

// What there is to do on a new server before the first machine installs itself, and how far that has come.

export interface Step {
  icon: string;
  colour: string;
  title: string;
  about: string;
  far: string; // how far it has come, in words
  state: "open" | "coming" | "done"; // nobody has to wait for what is on its way
  deed: { words: string; by: Role; to?: RouteLocationRaw }; // what is to be pressed. The first of them gets something.
}

export interface Known {
  overview: Overview;
  systems: System[];
  status: Status | null; // until this and the next one were read
  loaders?: Bootloaders;
}

type Far = Pick<Step, "far" | "state">;
const OPEN: Far = { far: "", state: "open" };

export const steps = ({ overview, systems, status, loaders }: Known): Step[] => [
  {
    icon: "boxes",
    colour: "slate",
    title: "Get the bootloaders",
    about: "The five small files a machine starts from.",
    ...loadersFar(status, loaders),
    deed: { words: "Get them", by: "operator" },
  },
  {
    icon: "disc",
    colour: "gold",
    title: "Get a system",
    about: "Debian, Ubuntu, Rocky, Windows and others, from whoever makes them.",
    ...systemsFar(overview, systems),
    deed: { words: "Get one", by: "operator", to: { name: "media" } },
  },
  {
    icon: "hdd-stack",
    colour: "slate",
    title: "Add a machine",
    about: "Its name and its MAC. What it boots, you pick by its icon.",
    ...(overview.machines
      ? { far: `${count(overview.machines, "machine is", "machines are")} here.`, state: "done" }
      : OPEN),
    deed: { words: "Add one", by: "operator", to: { name: "machines", query: { add: null } } },
  },
  {
    icon: "hdd-network",
    colour: "orange",
    title: "Have them boot from here",
    about: "Netboot can tell them itself, or your DHCP server can.",
    ...askedFar(overview, status),
    deed: { words: "Set it up", by: "admin", to: { name: "settings-network-boot" } },
  },
];

function loadersFar(status: Status | null, loaders?: Bootloaders): Far {
  const all = loaders?.files.filter(({ windows }) => !windows);
  const missing = all ? all.filter(({ here }) => !here).length : status?.bootloaders.missing;
  if (missing === 0) return { far: "They are here.", state: "done" };
  if (loaders?.last?.state === "coming") return { far: "They are on their way.", state: "coming" };
  if (loaders?.last?.state === "failed") return { ...OPEN, far: `Getting them did not work: ${loaders.last.reason}` };
  return OPEN;
}

function systemsFar({ can_boot }: Overview, systems: System[]): Far {
  const say = (of: System["state"], one: string, several = one): string => {
    const names = systems.filter(({ state }) => state === of).map(({ name }) => name);
    return names.length ? `${some(names)} ${names.length === 1 ? one : several}.` : "";
  };
  const coming = say("coming", "is on its way", "are on their way");
  if (can_boot) return { far: coming || say("ready", "is here", "are here"), state: "done" };
  return coming ? { far: coming, state: "coming" } : { ...OPEN, far: say("failed", "did not get here") };
}

// They do when this server tells them to, or when one of them has asked already because another server did.
function askedFar({ strangers }: Overview, status: Status | null): Far {
  if (status?.dhcp.status === "listening") return { far: "Netboot does.", state: "done" };
  return strangers.count ? { far: "The first one has asked.", state: "done" } : OPEN;
}
