// SPDX-License-Identifier: Apache-2.0

// same says whether two things hold the same, of what JSON can hold. Which of several names comes first is no difference:
// one that is taken away and written again comes last.
export const same = (a: unknown, b: unknown): boolean => JSON.stringify(a, byName) === JSON.stringify(b, byName);

const byName = (_: string, value: unknown): unknown =>
  value && typeof value === "object" && !Array.isArray(value)
    ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1)))
    : value;
