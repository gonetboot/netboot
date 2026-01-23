// SPDX-License-Identifier: Apache-2.0

// slug is a name for where not every character will do: a path, a hostname, a file. Debian 13 is debian-13. The server
// works out the same (services/names), and has the last word.
export function slug(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9._]+/g, "-")
    .replace(/^[-._]+|[-._]+$/g, "");
}
