import axios, { AxiosError, type AxiosInstance } from "axios";

import type { ErrorBody } from "@/types/api";

/**
 * The one HTTP client.
 *
 * baseURL is empty because the interface is served by the same process that
 * serves the API, and the Vite dev server proxies to it — so it is same-origin
 * in development and in production. That is what makes CORS not a thing this
 * project has to configure, and it is why the Content-Security-Policy can set
 * `connect-src 'self'`.
 */
const client: AxiosInstance = axios.create({
  baseURL: "",
  headers: { "Content-Type": "application/json" },
  // Long enough for a first-run migration on a slow database, short enough
  // that a hung request eventually surfaces as an error rather than a spinner
  // nobody can explain.
  timeout: 30_000,
});

/**
 * How the client reaches the auth store.
 *
 * Injected rather than imported, to break the cycle: the store needs the client
 * to make requests, and the client needs the store to know the token. Passing
 * the two functions in leaves the dependency going one way.
 */
interface AuthHooks {
  getToken: () => string | null;
  onUnauthorized: () => void;
}

let hooks: AuthHooks = {
  getToken: () => null,
  onUnauthorized: () => {},
};

export function configureAuth(next: AuthHooks): void {
  hooks = next;
}

client.interceptors.request.use((config) => {
  const token = hooks.getToken();
  if (token) {
    config.headers.set("Authorization", `Bearer ${token}`);
  }
  return config;
});

client.interceptors.response.use(
  (response) => response,
  (error: AxiosError<ErrorBody>) => {
    // A 401 on the login endpoint is a wrong password, not an expired session.
    // Signing the caller out there would clear a token they never had and
    // bounce them to the page they are already on.
    const isLogin = error.config?.url?.includes("/auth/login") ?? false;

    if (error.response?.status === 401 && !isLogin) {
      hooks.onUnauthorized();
    }
    return Promise.reject(error);
  },
);

export default client;

/**
 * The message to show for a failed request.
 *
 * The server's own wording is preferred, because it was written for the person
 * reading it and it names the field or the constraint that failed. The
 * fallbacks are for the cases where there is no response at all — the server is
 * down, the network is gone — which axios reports without a body.
 */
export function errorMessage(error: unknown, fallback = "Something went wrong."): string {
  if (!axios.isAxiosError(error)) {
    return error instanceof Error ? error.message : fallback;
  }

  const body = (error as AxiosError<ErrorBody>).response?.data;
  if (body?.error) {
    return body.error;
  }
  if (error.code === "ECONNABORTED") {
    return "The server took too long to respond.";
  }
  if (!error.response) {
    return "Could not reach the server.";
  }
  return fallback;
}

/** The machine-readable code for a failed request, or "". */
export function errorCode(error: unknown): string {
  if (!axios.isAxiosError(error)) {
    return "";
  }
  return (error as AxiosError<ErrorBody>).response?.data?.code ?? "";
}

/** The structured detail for a failed request, if there is any. */
export function errorDetails(error: unknown): Record<string, unknown> {
  if (!axios.isAxiosError(error)) {
    return {};
  }
  return (error as AxiosError<ErrorBody>).response?.data?.details ?? {};
}

/**
 * The request id, which appears in the server's log line for the same request.
 *
 * Shown alongside a 500 so that a report of "it broke" can be connected to what
 * actually happened, without anyone having to reproduce it.
 */
export function errorRequestID(error: unknown): string {
  if (!axios.isAxiosError(error)) {
    return "";
  }
  return (error as AxiosError<ErrorBody>).response?.data?.request_id ?? "";
}

/** The HTTP status of a failed request, or 0 when there was no response. */
export function errorStatus(error: unknown): number {
  if (!axios.isAxiosError(error)) {
    return 0;
  }
  return error.response?.status ?? 0;
}
