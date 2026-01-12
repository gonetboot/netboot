// SPDX-License-Identifier: Apache-2.0

// next is where to go after signing in, from what the address says. Anybody can make a link to the sign-in page, so it
// is only followed to a page of this server, and never to somewhere else.
export function next(wanted: unknown): string {
  if (typeof wanted !== "string" || !wanted.startsWith("/")) return "/";
  const at = new URL(wanted, location.origin);
  return at.origin === location.origin ? at.pathname + at.search + at.hash : "/";
}
