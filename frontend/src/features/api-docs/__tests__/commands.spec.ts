// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { asCurl, nameOf } from "@/features/api-docs/commands";
import { reference } from "@/features/api-docs/reference";

const SERVER = "https://netboot.example.net";
const ADD = {
  method: "POST",
  path: "/api/v1/machines",
  body: `{ "name": "web01", "comment": "Alice's" }`,
};

describe("an example of the API", () => {
  it("is a command", () => {
    expect(asCurl({ method: "GET", path: "/api/v1/auth/me" }, SERVER)).toBe(
      `curl --header "Authorization: Bearer $TOKEN" \\\n  ${SERVER}/api/v1/auth/me`,
    );
    const { body } = ADD;
    expect(asCurl(ADD, SERVER)).toBe(
      `curl --header "Authorization: Bearer $TOKEN" \\\n  --json '${body.replaceAll("'", `'\\''`)}' \\\n  ${SERVER}/api/v1/machines`,
    );
    expect(asCurl({ method: "PATCH", path: "/x", body: "{}" }, SERVER)).toContain("--request PATCH \\\n  --json '{}'");
  });

  it("is called what the list of requests says that it does", () => {
    const chapters = reference(SERVER);
    expect(nameOf(ADD, chapters)).toBe("Machines: add one");
    expect(nameOf({ method: "GET", path: "/api/v1/machines/1" }, chapters)).toBe(
      "Machines: all there is to say of one",
    );
    expect(nameOf({ method: "GET", path: "/api/v1/nowhere" }, chapters)).toBe("GET /api/v1/nowhere");
  });
});
