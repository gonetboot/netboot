// SPDX-License-Identifier: Apache-2.0

import type { Arch } from "@/content/methods";
import type { Bootloaders, Life, Offer, Origin, Release, System } from "@/features/media/api";
import { amount, amountOf } from "@/utils/bytes";
import { date, dayFrom, month, roughly } from "@/utils/time";
import { capital, count, some } from "@/utils/words";

// What is said of the systems.

// tried is where one is coming from, or did not come from.
export const tried = (system: System): Origin => system.again ?? system;

// here says whether machines can have one, whatever became of getting it again.
export const here = (system: System): boolean => system.files > 0;

// hostOf is who an address leads to.
export const hostOf = (address: string): string => (URL.canParse(address) ? new URL(address).host : address);

// broughtBy says where one that is here is from, after how large it is.
export function broughtBy({ source, from, by }: Origin): string {
  switch (source) {
    case "mirror":
      return "from its mirror";
    case "upload":
      return `uploaded by ${by}`;
    case "address":
      return `from ${hostOf(from)}`;
    case "server":
      return "from an image on this server";
  }
}

// booted says who boots one.
export const booted = ({ machine_count }: System): string =>
  machine_count ? `${count(machine_count, "machine boots", "machines boot")} it` : "Nobody boots it";

// howFar is how much of one has come.
export function howFar({ came, all, unpacking }: System): string {
  if (unpacking) return all ? `${amountOf(came, all)} unpacked` : "Unpacking it";
  if (all) return amountOf(came, all);
  return came ? `${amount(came)} so far` : "It has just begun";
}

// howLong is how long the rest takes, once that can be told, or who has to be done first.
export function howLong({ seconds_left, waiting_for }: System): string {
  if (waiting_for.length) return `Waiting for ${toFinish(waiting_for)} from the files that are here now.`;
  return seconds_left === null ? "On its way" : `${capital(roughly(seconds_left))} left`;
}
export const toFinish = (machines: string[]): string => `${some(machines)} to finish installing`;

// percentOf is how much of one that is, or nothing while nobody knows.
export const percentOf = ({ came, all }: System): number | undefined =>
  all ? Math.min(Math.round((came / all) * 100), 100) : undefined;

// kept says whether trying again goes on from where one stopped. That is so of what the server fetches by itself.
export const kept = (system: System): boolean =>
  system.came > 0 && ["mirror", "address"].includes(tried(system).source);

// stopped is what became of one that did not get here.
export function stopped(system: System): string {
  if (here(system)) return `Getting ${system.name} again did not work`;
  const partly = system.came > 0 && system.came < system.all;
  return partly ? `${system.name} stopped at ${amountOf(system.came, system.all)}` : `${system.name} is not here`;
}

// versionsOf is which versions there are of a system: those that are still mended, or those past their end of life. Of one
// that is always the newest there is a word for that.
export function versionsOf({ releases }: Offer, ended = false): string {
  const those = releases.filter((one) => one.ended === ended);
  return capital(those.map(({ version }) => version).join(", "));
}

// aboutRelease is what there is to know of a version beside its number, and of the system that this server has of it. When
// its end of life is or was stands on a line of its own.
export function aboutRelease({ codename, ended, end_of_life: last }: Release, system?: System): string {
  const already = system && (system.state === "coming" ? "on its way" : "here already");
  return [
    capital([codename, already].filter(Boolean).join(", ")),
    last && `${ended ? "Ended" : "Until"} ${month(dayFrom(last))}`,
  ]
    .filter(Boolean)
    .join("\n");
}

// endOf says of a version when its end of life was, or will be. It is nothing where nobody has said.
export function endOf({ name, ended, end_of_life: last }: Release): string {
  if (!last) return "";
  if (!ended) return `${name} goes end of life on ${date(dayFrom(last))}.`;
  return `${name} went end of life on ${date(dayFrom(last))}, and gets no more free updates.`;
}

// warned is the same of a system that is here. While there is more than half a year left, there is nothing to say.
const HALF_A_YEAR = 183 * 24 * 3600 * 1000; // ms
export function warned({ ended, end_of_life: last }: Life, now: Date): string {
  if (!last || (!ended && dayFrom(last).getTime() - now.getTime() > HALF_A_YEAR)) return "";
  return `End of life ${ended ? "since" : "on"} ${date(dayFrom(last), now)}`;
}

// lackingLoaders says what cannot start without the bootloaders that are missing. It is nothing when all of them are here.
export function lackingLoaders({ files }: Bootloaders): string {
  const first = files.filter(({ windows }) => !windows);
  const missing = first.filter((one) => !one.here).length;
  if (missing === first.length) return "Machines can’t start: the bootloaders are missing";
  if (missing)
    return `Some machines can’t start: ${missing} of the ${first.length} bootloaders ${missing === 1 ? "is" : "are"} missing`;
  return files.every((one) => one.here) ? "" : "Windows can’t start: its bootloader is missing";
}

// offered is what a system is called where somebody gets it.
export const offered = ({ id, label }: Offer): string => (id === "other" ? "something else" : label);

// forArch is what a system is called that is for these machines. Most are of the first kind, which it does not say.
export const forArch = (name: string, arch: Arch): string => (arch === "x86_64" ? name : `${name} (${arch})`);

// bring says why a system that has no mirror takes an image. Two makers let nobody fetch what they make.
const MAKERS: Record<string, string> = { "windows-server": "Microsoft", windows: "Microsoft", rhel: "Red Hat" };
export const bring = ({ id, label, mirror }: Offer): string =>
  mirror || id === "other"
    ? ""
    : `${MAKERS[id] ?? label} has no mirror this server may fetch from, so you bring the image.`;
