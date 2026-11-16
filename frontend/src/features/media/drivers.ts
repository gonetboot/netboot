// SPDX-License-Identifier: Apache-2.0

import type { Driver, DriverKind } from "@/features/media/api";
import { date } from "@/utils/time";

// What is said of the drivers for Windows.

export const KINDS: Record<DriverKind, { icon: string; name: string }> = {
  network: { icon: "ethernet", name: "Network card" },
  storage: { icon: "device-hdd", name: "Disk controller" },
  system: { icon: "motherboard", name: "System" },
  other: { icon: "cpu", name: "Other" },
};

// The Windows that Netboot installs, by the build that each begins with.
const FIRST = 10240;
const BUILDS: [build: number, name: string][] = [
  [14393, "Windows Server 2016"],
  [17763, "Windows Server 2019"],
  [20348, "Windows Server 2022"],
  [22000, "Windows 11"],
  [26100, "Windows Server 2025"],
];

// onlyFor is what a driver is no use without, and nothing for one that every Windows on a PC can have.
function onlyFor({ variants }: Driver): string[] {
  const since = Math.min(...variants.map((one) => one.since));
  const name = BUILDS.find(([build]) => build >= since)?.[1];
  return [
    ...(since > FIRST ? [name ? `for ${name} and later` : `for Windows from build ${since} on`] : []),
    ...(variants.some(({ arches }) => arches.includes("x86_64")) ? [] : ["for Arm"]),
  ];
}

// aboutDriver is who made it, which one it is and what it is only for.
export function aboutDriver(driver: Driver): string {
  const { version, date: day } = driver.variants[0]!;
  const which = [version, day && `of ${date(new Date(`${day}T00:00`))}`].filter(Boolean).join(" ");
  return [driver.maker, which, ...onlyFor(driver)].filter(Boolean).join(", ");
}
