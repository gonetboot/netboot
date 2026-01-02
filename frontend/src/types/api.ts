// Hand-written mirrors of the Go response types.
//
// Written rather than generated, deliberately. Writing them by hand means the
// shape the interface depends on is a decision somebody made, and a field that
// disappears from the API breaks a type check here rather than becoming
// `undefined` at runtime in front of a user.

/** The envelope every non-2xx response uses. */
export interface ErrorBody {
  error: string;
  code: string;
  details?: Record<string, unknown>;
  request_id?: string;
}

/** The envelope for an unpaginated collection. */
export interface List<T> {
  items: T[];
}

/** The envelope for a page of a collection. Limit and offset are what the
 *  server actually used, which is not always what was asked for. */
export interface Page<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}

/** GET /health. */
export interface Health {
  status: "ok" | "degraded";
  version: string;
  database: string;
  interface: boolean;
}
