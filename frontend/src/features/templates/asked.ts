// SPDX-License-Identifier: Apache-2.0

// Asked is a name in a file, or in what is said about it, that somebody wants to know more of, and where it stands.
export interface Asked {
  name: string; // of a value that machines have, or of a snippet
  snippet: boolean;
  with: string[]; // more values that the same thing is made of
  at: DOMRect;
}

// asking is it for something that is pressed.
export const asking = (event: Event, name: string, more: Partial<Asked> = {}): Asked => ({
  name,
  snippet: false,
  with: [],
  at: (event.currentTarget as HTMLElement).getClientRects()[0] ?? new DOMRect(),
  ...more,
});
