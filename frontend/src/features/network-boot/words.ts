// SPDX-License-Identifier: Apache-2.0

import type { Listener } from "@/features/network-boot/api";
import { listensAt } from "@/utils/addresses";
import { listed } from "@/utils/words";

// howItRuns says what has become of a listener: Running, on port 67.
export function howItRuns({ status, addresses }: Listener): string {
  if (status !== "listening") return { off: "Off now", starting: "Starting", failed: "Not running" }[status];
  const places = addresses.map((address) => ({ address, ...listensAt(address) }));
  if (places.some(({ only }) => only))
    return `Running, on ${listed(places.map(({ address, port, only }) => (only ? address : `port ${port}`)))}`;
  return `Running, on ${places.length > 1 ? "ports" : "port"} ${listed(places.map(({ port }) => port))}`;
}
