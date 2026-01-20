// SPDX-License-Identifier: Apache-2.0

// The first account of each server, which setup.ts makes. The tests begin signed in with it.
export const ALICE = { username: "alice", password: "correct horse battery" };

// Where a browser is kept that she is signed in with. The folder is emptied before each run.
export const signedInWith = (browser: string): string => `test-results/alice-${browser}.json`;
