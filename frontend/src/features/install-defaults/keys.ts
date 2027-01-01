// SPDX-License-Identifier: Apache-2.0

// An SSH public key, a line as in the files that end in .pub: its kind, the key itself, and whose it is, in the words of
// whoever made it. There can be options in front of all that.
export interface PublicKey {
  line: string;
  kind: string; // as in ssh-ed25519, and nothing where the line is no key
  key: string;
  name: string; // which may be nothing
}

const SHAPE = /(?:^|\s)((?:ssh|ecdsa|sk)-[a-z0-9@.-]+)\s+(AAAA[A-Za-z0-9+/]+={0,2})(?:\s+(.*))?$/;

function readKey(line: string): PublicKey {
  const [, kind = "", key = "", name = ""] = SHAPE.exec(line) ?? [];
  return isWhole(kind, key) ? { line, kind, key, name } : { line, kind: "", key: "", name: "" };
}

// readKeys is those of a text with one to a line.
export const readKeys = (text: string): PublicKey[] =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map(readKey);

// A key is made of parts, each after how long it is, and the first of them is its kind again. By that one is told of which
// the end was not copied along.
function isWhole(kind: string, key: string): boolean {
  let bytes: Uint8Array<ArrayBuffer>;
  try {
    bytes = Uint8Array.from(atob(key), (letter) => letter.charCodeAt(0));
  } catch {
    return false;
  }
  const lengths = new DataView(bytes.buffer);
  let at = 0;
  while (at + 4 <= bytes.length) {
    const from = at + 4;
    const to = from + lengths.getUint32(at);
    if (at === 0 && new TextDecoder().decode(bytes.subarray(from, to)) !== kind) return false;
    at = to;
  }
  return at > 0 && at === bytes.length;
}

// begins is enough of a key to tell it by.
export const begins = ({ key }: PublicKey): string => `${key.slice(0, 9)}…${key.slice(-4)}`;

// about is a key in words: An ed25519 key, named carla@laptop.
export function about({ kind, name }: PublicKey): string {
  const kinds = { ed25519: "An ed25519 key", ecdsa: "An ECDSA key", rsa: "An RSA key" };
  const what = Object.entries(kinds).find(([one]) => kind.includes(one))?.[1] ?? "A key";
  return name ? `${what}, named ${name}.` : `${what} without a name.`;
}
