// SPDX-License-Identifier: Apache-2.0

import type { Service } from "@/api/types";
import { listed } from "@/utils/words";

// What is said of a part of this server that is meant to run and does not.

export interface Failed {
  name: string;
  means: string; // for the machines, in a few words
  why: string;
  still: string; // what goes on all the same, or does not
}

const HTTP = {
  name: "HTTP for machines",
  means: "Machines cannot fetch what they boot",
  still: "Until it runs, no machine gets further than its bootloader. These pages have a port of their own.",
};
const TFTP = {
  name: "TFTP",
  means: "Machines cannot fetch their bootloader",
  still: "Machines that boot by HTTP still start, and what is installing carries on.",
};
const DHCP = {
  name: "DHCP",
  means: "Machines are not told where to boot",
  still: "Until it runs, this server tells no machine where to boot.",
};
const HTTPS = {
  name: "HTTPS",
  means: "These pages do not come over HTTPS",
  still: "They are there over plain HTTP, and machines notice nothing of it.",
};

// Parts is what can be asked about it, and any of them can be left out.
export type Parts = Partial<Record<"http" | "tftp" | "dhcp" | "https", Service>>;

export function notRunning({ http, tftp, dhcp, https }: Parts): Failed[] {
  const all: [Service | undefined, Omit<Failed, "why">][] = [
    [http, HTTP],
    [tftp, TFTP],
    [dhcp, DHCP],
    [https, HTTPS],
  ];
  return all.flatMap(([is, about]) => (is?.status === "failed" ? [{ ...about, why: is.why }] : []));
}

// are begins a sentence about them: TFTP is, or TFTP and DHCP are.
export const are = (failed: Failed[]): string =>
  `${listed(failed.map(({ name }) => name))} ${failed.length > 1 ? "are" : "is"}`;
