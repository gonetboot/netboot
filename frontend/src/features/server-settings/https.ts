// SPDX-License-Identifier: Apache-2.0

import type { Https } from "@/features/server-settings/api";

// Where these pages are over HTTPS and without it, seen from where the browser has them now.

export const httpsAt = (port: number): string => `https://${location.hostname}${port === 443 ? "" : `:${port}`}`;
export const plainAt = (port: string): string => `http://${location.hostname}${port === "80" ? "" : `:${port}`}`;

// isHere is whether the browser has this page from there, and not from a proxy that has HTTPS as well.
export const isHere = ({ status, port }: Https): boolean => status === "listening" && location.origin === httpsAt(port);

// goesOnAt is where a page goes on that came over HTTPS, once that is off, or somewhere else, or shows another certificate:
// a browser has to be asked about that one before it lets the page ask for anything. It is nothing where the page can stay.
export function goesOnAt(before: Https, now: Https, plain: string): string {
  if (!isHere(before)) return "";
  if (now.status !== "listening") return plain;
  const same = now.port === before.port && now.certificate?.sha256 === before.certificate?.sha256;
  return same ? "" : httpsAt(now.port);
}
