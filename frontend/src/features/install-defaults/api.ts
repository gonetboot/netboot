// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Values } from "@/utils/values";

// What every machine is told where nothing nearer to it says otherwise. For operators.

interface Told {
  variables: Values;
}

export const getDefaults = async (): Promise<Values> => (await call<Told>("GET", "/settings/install")).variables;

// Whatever is not named stays as it is, and null takes one away.
export const changeDefaults = async (variables: Record<string, string | null>): Promise<Values> =>
  (await call<Told>("PATCH", "/settings/install", { variables })).variables;
