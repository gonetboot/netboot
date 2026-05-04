// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Named } from "@/api/types";

// ---- what can be done with several, all of them or none

// Asked is how many machines will do what was asked of all of them, and which will not.
export interface Asked {
  asked: number;
  not_asked: (Named & { why: string })[];
}
// The one has those install that do, over what is on their disks. The other has those start what they boot that only start,
// and wipes nothing.
export const install = (ids: number[]): Promise<Asked> => call("POST", "/machines/install", { ids });
export const start = (ids: number[]): Promise<Asked> => call("POST", "/machines/start", { ids });
