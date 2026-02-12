// SPDX-License-Identifier: Apache-2.0

// IPv4 addresses as numbers, so that a network can be counted through.

// Block is addresses that follow on one another: a network, or a part of one.
export interface Block {
  first: number;
  size: number;
}

// numberOf is an address as a number, and NaN for what is none. That is in no block.
export function numberOf(address: string): number {
  const parts = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(address.trim())?.slice(1).map(Number);
  return parts?.every((part) => part < 256) ? parts.reduce((n, part) => n * 256 + part) : NaN;
}

export function addressOf(n: number): string {
  return [24, 16, 8, 0].map((bits) => Math.floor(n / 2 ** bits) % 256).join(".");
}

// blockOf is the addresses of a network as somebody writes it, and nothing where there is no such network.
export function blockOf(subnet: string): Block | undefined {
  const [address = "", bits = ""] = subnet.trim().split("/");
  const n = numberOf(address);
  if (Number.isNaN(n) || !/^\d+$/.test(bits) || Number(bits) < 8 || Number(bits) > 30) return undefined;
  const size = 2 ** (32 - Number(bits));
  return { first: Math.floor(n / size) * size, size };
}

// between is from one address to another, both of them included, and nothing where they are not in that order.
export function between(from: string, to: string): Block | undefined {
  const first = numberOf(from);
  const size = numberOf(to) - first + 1;
  return size > 0 ? { first, size } : undefined;
}

export const holds = (block: Block, n: number): boolean => n >= block.first && n < block.first + block.size;

export const lastOf = (block: Block): number => block.first + block.size - 1;

// fromTo is a block in words: 10.20.0.0 to 10.20.0.255.
export const fromTo = (block: Block): string => `${addressOf(block.first)} to ${addressOf(lastOf(block))}`;

const MOST_SQUARES = 256;
const SMALLEST_BLOCK = 16;

// split is a block as the squares of a map, never more than 256. Each is an address, or a block of them where there are more.
export function split(block: Block): Block[] {
  const size = block.size > MOST_SQUARES ? Math.max(SMALLEST_BLOCK, block.size / MOST_SQUARES) : 1;
  return Array.from({ length: block.size / size }, (_, i) => ({ first: block.first + i * size, size }));
}
