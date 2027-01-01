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

// Whoever wants to know, of every request, whether Netboot was there to answer it. The connection store does.
const watchers = new Set<(answers: boolean) => void>();

// onAnswer adds one, and gives back what removes it.
export function onAnswer(watcher: (answers: boolean) => void): () => void {
  watchers.add(watcher);
  return () => watchers.delete(watcher);
}

// Whoever wants to know that something was changed here. The frame does, because the menu says how many there are of
// everything.
const readers = new Set<() => void>();

// onChange adds one, and gives back what removes it.
export function onChange(reader: () => void): () => void {
  readers.add(reader);
  return () => readers.delete(reader);
}

function notReached(): ApiError {
  watchers.forEach((watcher) => watcher(false));
  return new ApiError(0, NOT_REACHED);
}

// What a proxy in front of Netboot says while it does not find it. One of them says 404 until it knows that Netboot is
// there again. Netboot itself says everything in JSON.
const FROM_A_PROXY = [404, 502, 503, 504];

// fromJSON is undefined for what is none.
function fromJSON(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

// refusal is the error for an answer that is one.
function refusal(status: number, body: Refused): ApiError {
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

// How long the server has for an answer. What is only read is there in a moment, and a page that waits for it shows
// what is old as if it were so. What is done can take longer: a directory that is tried out has a minute itself. After
// two the server hangs up.
const TO_READ_MS = 20_000;
const TO_DO_MS = 120_000;
const TO_ANSWER_MS = 10_000; // a question of somebody who is in the middle of writing
const TO_LIVE_MS = 5_000; // the one whether it is there at all, which it answers in three seconds at the latest
const DOUBTED_AFTER_MS = 4_000; // when what is done has no answer yet, and it is asked that one

// endOnceGone ends a request once the server does not even say that it is there. What is done can take a while, but
// whoever saves something hears within seconds that it went nowhere. It gives back what stops it.
function endOnceGone(request: AbortController): () => void {
  let timer: number | undefined;
  let isOver = false;
  const doubt = (): void => {
    timer = isOver ? undefined : window.setTimeout(look, DOUBTED_AFTER_MS);
  };
  const look = (): void => {
    void health().then(doubt, ({ status }: ApiError) => (status ? doubt() : request.abort()));
  };
  doubt();
  return () => {
    isOver = true;
    window.clearTimeout(timer);
  };
}

// ask makes a request, and gives back what the server answered or throws an ApiError. The session's cookie goes along
// by itself, because the server is where the page came from. A file is sent as it is, and so is a form with several, for
// as long as that takes, and everything else as JSON.
async function ask<T>(
  method: string,
  url: string,
  body?: unknown,
  signal?: AbortSignal,
  within?: number, // for what changes nothing
): Promise<T> {
  const isFile = body instanceof Blob || body instanceof FormData;
  const asJSON = body !== undefined && !isFile;
  const gone = new AbortController();
  const ends = signal ? [signal, gone.signal] : [gone.signal];
  const answered = method === "GET" || within || isFile ? () => undefined : endOnceGone(gone);
  if (!isFile) ends.push(AbortSignal.timeout(within ?? (method === "GET" ? TO_READ_MS : TO_DO_MS)));
  let answer: Response;
  try {
    answer = await fetch(url, {
      method,
      signal: AbortSignal.any(ends),
      headers: asJSON ? { "Content-Type": "application/json" } : {},
      body: asJSON ? JSON.stringify(body) : body,
    });
  } catch {
    answered();
    signal?.throwIfAborted();
    throw notReached();
  }
  const text = await answer.text().catch(() => ""); // one that breaks off says no more than its status
  answered();
  signal?.throwIfAborted();
  const { ok, status } = answer;
  const read = fromJSON(text);
  if (read === undefined && status !== 204 && (ok || FROM_A_PROXY.includes(status))) throw notReached();
  watchers.forEach((watcher) => watcher(true));
  if (!ok) throw refusal(status, (read ?? {}) as Refused);
  if (method !== "GET" && !within) readers.forEach((reader) => reader());
  return read as T;
}

export interface Health {
  status: string;
  version: string;
}

// health asks whether the server is well, and which version it is. Anybody may.
export function health(): Promise<Health> {
  return ask<Health>("GET", "/health", undefined, undefined, TO_LIVE_MS);
}

// call asks the API.
export function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  return ask<T>(method, `/api/v1${path}`, body, signal);
}

// question sends something to be told of it, and changes nothing. Nobody is left waiting for long, because it is asked
// while they write.
export function question<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  return ask<T>("POST", `/api/v1${path}`, body, signal, TO_ANSWER_MS);
}

const LARGEST_PART = 500; // the server sends no more of a list at once

// callForAll reads a list that the server sends in parts, to its end.
export async function callForAll<T>(path: string): Promise<T[]> {
  const items: T[] = [];
  for (;;) {
    const part = await call<{ items: T[]; total: number }>(
      "GET",
      `${path}?limit=${LARGEST_PART}&offset=${items.length}`,
    );
    items.push(...part.items);
    if (!part.items.length || items.length >= part.total) return items;
  }
}
