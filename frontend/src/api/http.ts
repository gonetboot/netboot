// SPDX-License-Identifier: Apache-2.0

// How the interface talks to its server: one function that asks, and the error it throws when the server refuses.

// ApiError is a request that the server refused.
export class ApiError extends Error {
  constructor(
    readonly status: number, // 0 when the server was not reached at all
    message: string, // a sentence for people
    readonly code = "", // what kind of refusal it is, for the interface to go by
    readonly fields: Readonly<Record<string, string>> = {}, // what is wrong with each field of the request
    readonly details: Readonly<Record<string, unknown>> = {},
    readonly requestId = "", // the number the server's log has it under
  ) {
    super(message);
  }
}

// Refused is how the server says it.
export interface Refused {
  error?: string;
  code?: string;
  fields?: Record<string, string>;
  details?: Record<string, unknown>;
  request_id?: string;
}

export const NOT_REACHED = "Netboot does not answer.";

// errorMessage is what to tell a person about something that went wrong.
export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : "Something went wrong on this page.";
}

// Whoever wants to know that the session has ended. The session store does, and cannot be told from here, because it
// is that store which uses this file.
const listeners = new Set<() => void>();

// onUnauthorized adds one, and gives back what removes it.
export function onUnauthorized(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

// refusal is the error for an answer that is one. For what does not go through call, such as an upload.
export function refusal(status: number, body: Refused): ApiError {
  if (status === 401) listeners.forEach((listener) => listener());
  return new ApiError(
    status,
    body.error ?? `The server answered ${status}, and did not say why.`,
    body.code,
    body.fields,
    body.details,
    body.request_id,
  );
}

// ask makes a request, and gives back what the server answered or throws an ApiError. The session's cookie goes along
// by itself, because the server is where the page came from.
async function ask<T>(method: string, url: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let answer: Response;
  try {
    answer = await fetch(url, {
      method,
      signal,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    if (signal?.aborted) throw e;
    throw new ApiError(0, NOT_REACHED);
  }
  if (answer.status === 204) return undefined as T;
  const read: unknown = await answer.json().catch(() => ({}));
  if (!answer.ok) throw refusal(answer.status, read as Refused);
  return read as T;
}

// call asks the API.
export function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  return ask<T>(method, `/api/v1${path}`, body, signal);
}
