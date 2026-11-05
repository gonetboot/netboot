// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { asCurl, asTask, nameOf } from "@/features/api-docs/commands";
import { reference } from "@/features/api-docs/reference";

const SERVER = "https://netboot.example.net";
const ADD = {
  method: "POST",
  path: "/api/v1/machines",
  body: `{
  "name": "web01",
  "comment": "Alice's",
  "stage": "no",
  "group_id": 1,
  "template_id": null,
  "cmdline": "url={{ autoinstall_url }}",
  "variables": {},
  "tags": [],
  "interfaces": [
    { "name": "eth0", "mac": "52:54:00:12:34:56", "fixed": true, "ipv6": { "prefix": 64 } },
    {}
  ],
  "ids": [1, "2"]
}`,
};

describe("an example of the API", () => {
  it("is a command", () => {
    expect(asCurl({ method: "GET", path: "/api/v1/auth/me" }, SERVER)).toBe(
      `curl --header "Authorization: Bearer $TOKEN" \\\n  ${SERVER}/api/v1/auth/me`,
    );
    const { body } = ADD;
    expect(asCurl(ADD, SERVER)).toBe(
      `curl --header "Authorization: Bearer $TOKEN" \\\n  --json '${body.replace("'", `'\\''`)}' \\\n  ${SERVER}/api/v1/machines`,
    );
    expect(asCurl({ method: "PATCH", path: "/x", body: "{}" }, SERVER)).toContain("--request PATCH \\\n  --json '{}'");
  });

  it("is a task, with quotes where YAML or Ansible would make something else of a text", () => {
    expect(asTask("Machines: add one", ADD, SERVER)).toBe(`- name: "Machines: add one"
  ansible.builtin.uri:
    url: https://netboot.example.net/api/v1/machines
    method: POST
    headers:
      Authorization: "Bearer {{ netboot_token }}"
    body_format: json
    body:
      name: web01
      comment: "Alice's"
      stage: "no"
      group_id: 1
      template_id: null
      cmdline: !unsafe "url={{ autoinstall_url }}"
      variables: {}
      tags: []
      interfaces:
        - name: eth0
          mac: "52:54:00:12:34:56"
          fixed: true
          ipv6:
            prefix: 64
        - {}
      ids:
        - 1
        - "2"
    status_code: [200, 201]`);
  });

  it("is a task whose answer the next one can use, where it only reads", () => {
    expect(asTask("Activity: who a token is of", { method: "GET", path: "/api/v1/auth/me" }, SERVER))
      .toBe(`- name: "Activity: who a token is of"
  ansible.builtin.uri:
    url: https://netboot.example.net/api/v1/auth/me
    headers:
      Authorization: "Bearer {{ netboot_token }}"
  register: answer`);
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
