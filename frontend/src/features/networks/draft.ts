// SPDX-License-Identifier: Apache-2.0

import { ApiError } from "@/api/http";
import type { NetworkSettings } from "@/api/types";
import type { NetworkRequest } from "@/features/networks/api";
import { addressOf, blockOf } from "@/utils/addresses";

// Range is the addresses that are given out, both of them included.
export interface Range {
  from: string;
  to: string;
}

// NetworkDraft is a network as it is written in the fields of a form.
export interface NetworkDraft {
  name: string;
  comment: string;
  subnet: string;
  gateway: string;
  name_servers: string; // with commas between them
  domain: string;
  mtu: string;
  range: Range | null; // null while none are given out
}

export function draftOf({ mtu, name_servers, range_from, range_to, ...network }: NetworkSettings): NetworkDraft {
  const { name, comment, subnet, gateway, domain } = network;
  return {
    name,
    comment,
    subnet,
    gateway,
    name_servers: name_servers.join(", "),
    domain,
    mtu: mtu ? String(mtu) : "",
    range: range_from ? { from: range_from, to: range_to } : null,
  };
}

// requestOf is what the server is told of a draft, or of what was changed in one.
export function requestOf({ mtu, name_servers, range, ...words }: Partial<NetworkDraft>): NetworkRequest {
  const request: NetworkRequest = { ...words };
  if (name_servers !== undefined) request.name_servers = name_servers.split(/[\s,]+/).filter(Boolean);
  if (mtu !== undefined) request.mtu = mtuOf(mtu.trim());
  if (range !== undefined) {
    request.range_from = range?.from ?? "";
    request.range_to = range?.to ?? "";
    // To the server a range without its ends says that none are given out. Where the addresses of the network are wrong
    // as well, it is those that have to be put right first.
    const isEmpty = range && !range.from.trim() && !range.to.trim();
    if (isEmpty && (words.subnet === undefined || blockOf(words.subnet))) {
      const wrong = "Say where they begin and end, or switch this off.";
      throw new ApiError(422, wrong, "invalid", { range_from: wrong });
    }
  }
  return request;
}

// mtuOf is 0 for none. Words are sent as a number that no MTU is, so that the server says so with all else that is wrong.
function mtuOf(written: string): number {
  if (!written) return 0;
  return /^\d{1,9}$/.test(written) ? Number(written) : -1;
}

// suggested is a range to begin with: from .100 to .199 in a network of 256 addresses, and as large a part of any other.
export function suggested(subnet: string): Range | undefined {
  const block = blockOf(subnet);
  if (!block) return undefined;
  const after = (n: number): number => block.first + Math.floor((block.size * n) / 256);
  return { from: addressOf(after(100)), to: addressOf(after(200) - 1) };
}
