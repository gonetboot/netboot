// SPDX-License-Identifier: Apache-2.0

import { EditorView } from "@codemirror/view";
import { vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { signedIn, type Answer } from "@/__tests__/server";
import type {
  Directive,
  Field,
  Filled,
  FormatInFull,
  Includer,
  Problem,
  Reading,
  SnippetInFull,
  Starter,
  TemplateInFull,
  TemplateInList,
} from "@/features/templates/api";
import { useToastsStore } from "@/stores/toasts";

// Answer files, snippets and what a server knows of them, for the tests of their pages.

// The editor looks where letters are on the screen, and here is none.
Range.prototype.getClientRects = () => [] as unknown as DOMRectList;

// ---- the files

const kept = { comment: "", starter: "", as_it_came: false, updated_at: "2000-10-19T09:00:00Z", version: "v1" };

export const templateOf = (id: number, name: string, more: Partial<TemplateInFull> = {}): TemplateInFull => ({
  ...kept,
  id,
  name,
  format: "kickstart",
  system: "",
  boot_entries: [],
  body: "",
  machines: [],
  ...more,
});
export const snippetOf = (id: number, name: string, more: Partial<SnippetInFull> = {}): SnippetInFull => ({
  ...kept,
  id,
  name,
  format: "any",
  for_windows: false,
  included_by: [],
  body: "",
  ...more,
});
export const byTemplate = (id: number, name: string): Includer => ({
  kind: "template",
  id,
  name,
  format: "preseed",
  system: "debian",
});

export const ROCKY = templateOf(3, "rhel-kickstart", {
  comment: "Finds its disk on any bus",
  system: "rocky",
  starter: "rhel-kickstart",
  as_it_came: true,
  boot_entries: [{ id: 3, name: "Rocky Linux 9", icon: "rocky" }],
  machines: [
    { id: 21, name: "ceph01", boot_entry_id: 3 },
    { id: 22, name: "ceph02", boot_entry_id: 3 },
  ],
  body: 'text\nlang en_US.UTF-8\n\nrootpw --lock\nselinux --enforcing\n%post\n{% include "ssh-authorized-keys" %}\n%end\n',
});
export const KEYS = snippetOf(6, "ssh-authorized-keys", {
  comment: "Puts in the keys that may sign in",
  starter: "ssh-authorized-keys",
  as_it_came: true,
  included_by: [byTemplate(1, "debian-preseed")],
  body: "mkdir -p /root/.ssh\n",
});

export const inList = ({ body, ...template }: TemplateInFull): TemplateInList => ({ ...template, beginning: body });

export const starterOf = (name: string, state: Starter["state"], id: number | null = null): Starter => ({
  name,
  comment: `About ${name}.`,
  format: "preseed",
  system: "debian",
  state,
  id,
});

// ---- what the server knows of a format

const field = (name: string, label: string, more: Partial<Field> = {}): Field => ({
  name,
  label,
  help: "",
  type: "text",
  default: "",
  options: [],
  ...more,
});
const directive = (id: string, label: string, description: string, more: Partial<Directive> = {}): Directive => ({
  id,
  label,
  description,
  repeatable: false,
  fields: [],
  ...more,
});

export const KICKSTART: FormatInFull = {
  id: "kickstart",
  choices: [
    field("filesystem", "Root filesystem", {
      type: "choice",
      default: "xfs",
      options: [
        { value: "xfs", name: "xfs" },
        { value: "ext4", name: "ext4" },
      ],
    }),
    field("separate_boot", "A /boot of its own, 1 GB", {
      type: "boolean",
      default: "true",
      help: "What guides expect.",
    }),
  ],
  sections: [
    {
      id: "mode",
      label: "Install mode and source",
      directives: [
        directive("text", "Install without a graphical installer", "Nobody is watching it."),
        directive("reboot", "Reboot when it finishes", "Without it the installer waits."),
      ],
    },
    {
      id: "accounts",
      label: "Accounts",
      directives: [
        directive("rootpw", "Lock the root password", "For a machine reached by key only."),
        directive("user", "An unprivileged account", "One local account.", {
          repeatable: true,
          fields: [
            field("name", "Username", { default: "admin" }),
            field("sudo", "Allow sudo", { type: "boolean", default: "true" }),
          ],
        }),
      ],
    },
  ],
};
export const NOTHING_KNOWN: FormatInFull = { id: "other", choices: [], sections: [] };

// reading finds each directive by how its lines begin, and these problems.
export const reading =
  (...problems: Problem[]) =>
  (sent: unknown): Reading => {
    const lines: Reading["lines"] = {};
    (sent as { body: string }).body.split("\n").forEach((line, i) => {
      const id = /^[a-z]+/.exec(line)?.[0];
      if (id) (lines[id] ??= []).push(i + 1);
    });
    return { lines, problems };
  };
export const problem = (title: string, more: Partial<Problem> = {}): Problem => ({
  title,
  more: "",
  line: 0,
  also: 0,
  stops: false,
  mend: "",
  ...more,
});
export const filled = (more: Partial<Filled>): Filled => ({ text: "", error: "", line: 0, snippet: "", ...more });

// ---- the pages

export const READ = "POST /formats/kickstart/read";
export const PLACE = "POST /formats/kickstart/place";

export async function open(address: string, more: Record<string, Answer> = {}): Promise<Opened> {
  const page = await openApp("/", {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /templates": { items: [inList(ROCKY)] },
    "GET /templates/3": ROCKY,
    "GET /snippets": { items: [KEYS] },
    "GET /snippets/6": KEYS,
    "GET /formats/kickstart": KICKSTART,
    "GET /formats/other": NOTHING_KNOWN,
    [READ]: reading(),
    "POST /formats/any/read": reading(),
    "POST /formats/other/read": reading(),
    ...more,
  });
  await page.router.push(address);
  await settled();
  return page;
}

// pause lets as much time go by as somebody takes who stops writing to think.
export async function pause(): Promise<void> {
  await vi.advanceTimersByTimeAsync(500);
  await settled();
}

export const editorOf = (page: Opened): EditorView =>
  EditorView.findFromDOM(page.app.get<HTMLElement>(".cm-editor").element)!;
export const textOf = (page: Opened): string => editorOf(page).state.doc.toString();

// write has somebody type words at the beginning of a line.
export async function write(page: Opened, line: number, words: string): Promise<void> {
  const view = editorOf(page);
  const at = view.state.doc.line(line).from;
  view.dispatch({
    changes: { from: at, insert: words },
    selection: { anchor: at + words.length },
    userEvent: "input.type",
  });
  await settled();
}

export const marked = (page: Opened, mark: "changed" | "wrong"): string[] =>
  page.app.findAll(`.cm-line.nb-line-${mark}`).map((line) => line.text());

export const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
export const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));
export const bar = (page: Opened): string =>
  page.app.find(".nb-save").exists() ? page.app.get(".nb-save p").text() : "";
export const more = async (page: Opened, item: string): Promise<void> => {
  await page.app.get("main .dropdown > button").trigger("click");
  await page.press(item);
};
