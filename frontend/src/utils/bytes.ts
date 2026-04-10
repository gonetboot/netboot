// SPDX-License-Identifier: Apache-2.0

// How large something is. As on the box of a disk, a GB is a thousand MB, and the server says it the same way.

const UNITS = ["bytes", "KB", "MB", "GB", "TB"];

function scaled(bytes: number): { by: number; unit: string } {
  let by = 1;
  let unit = 0;
  while (bytes / by >= 999.5 && unit < UNITS.length - 1) {
    by *= 1000;
    unit++;
  }
  return { by, unit: UNITS[unit]! };
}

const short = (value: number, whole = value): string => value.toFixed(whole < 9.95 ? 1 : 0).replace(/\.0$/, "");

// amount is so many bytes: 84 MB, and 5.6 GB.
export function amount(bytes: number): string {
  const { by, unit } = scaled(bytes);
  return `${short(bytes / by)} ${unit}`;
}

// amountOf is how much there is of something, and how much that will be: 3.4 of 5.6 GB. What is small is said as closely as
// the whole is, so that the two can be compared.
export function amountOf(bytes: number, all: number): string {
  const { by, unit } = scaled(all);
  return `${short(bytes / by, all / by)} of ${short(all / by)} ${unit}`;
}
