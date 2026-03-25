// SPDX-License-Identifier: Apache-2.0

import type { Listener, NetworkBoot } from "@/features/network-boot/api";
import { listensAt } from "@/utils/addresses";
import { listed } from "@/utils/words";

// Failed is something that is meant to run and does not.
export interface Failed {
  name: string;
  why: string;
  still: string; // what goes on all the same, or does not
}

export function notRunning({ tftp, dhcp }: NetworkBoot): Failed[] {
  const all: [Listener, Omit<Failed, "why">][] = [
    [tftp, { name: "TFTP", still: "Machines that boot by HTTP still start." }],
    [dhcp, { name: "DHCP", still: "Until it runs, this server tells no machine where to boot." }],
  ];
  return all.flatMap(([{ status, why }, about]) => (status === "failed" ? [{ ...about, why }] : []));
}

// howItRuns says what has become of a listener: Running, on port 67.
export function howItRuns({ status, addresses }: Listener): string {
  if (status !== "listening") return { off: "Off now", starting: "Starting", failed: "Not running" }[status];
  const places = addresses.map((address) => ({ address, ...listensAt(address) }));
  if (places.some(({ only }) => only))
    return `Running, on ${listed(places.map(({ address, port, only }) => (only ? address : `port ${port}`)))}`;
  return `Running, on ${places.length > 1 ? "ports" : "port"} ${listed(places.map(({ port }) => port))}`;
}
