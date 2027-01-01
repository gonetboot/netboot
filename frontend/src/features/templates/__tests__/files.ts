// SPDX-License-Identifier: Apache-2.0

import { EditorView } from "@codemirror/view";
import { vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { signedIn, type Answer } from "@/__tests__/server";
import type {
  Directive,
  Edit,
  Edited,
  Field,
  Filled,
  FormatInFull,
  Includer,
  Lines,
  Own,
  PartOfText,
  Problem,
  Reading,
  Said,
  SnippetInFull,
  Starter,
  TemplateInFull,
  TemplateInList,
  Values,
} from "@/features/templates/api";
import { edited } from "@/features/templates/editor";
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
  groups: [],
  machines: [],
  body: "",
  written_for: [],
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
  written_for: [
    { id: 21, name: "ceph01" },
    { id: 22, name: "ceph02" },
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

export const field = (name: string, label: string, more: Partial<Field> = {}): Field => ({
  name,
  label,
  help: "",
  empty: "",
  unit: "",
  type: "text",
  default: "",
  optional: false,
  options: [],
  when: null,
  own: null,
  shared: false,
  ...more,
});
export const directive = (
  id: string,
  label: string,
  description: string,
  more: Partial<Directive> = {},
): Directive => ({
  id,
  label,
  question: "",
  hint: "",
  description,
  required: false,
  repeatable: false,
  instead_of: "",
  offered: true,
  fields: [],
  ...more,
});
export const ownOf = (variable: string, otherwise: string): Own => ({
  variable,
  before: `{{ ${variable} | default("`,
  otherwise,
  after: `") }}`,
  alone: false,
});
const options = (...all: [value: string, name: string, says?: string][]): Field["options"] =>
  all.map(([value, name, says = ""]) => ({ value, name, says }));
const FILESYSTEM = field("filesystem", "File system", {
  type: "choice",
  default: "xfs",
  options: options(["xfs", "xfs"], ["ext4", "ext4"]),
  shared: true,
});

export const KICKSTART: FormatInFull = {
  id: "kickstart",
  placed: ["clean-up"],
  choices: [
    field("filesystem", "Root filesystem", {
      type: "choice",
      default: "xfs",
      options: options(["xfs", "xfs"], ["ext4", "ext4"]),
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
      label: "How it installs",
      directives: [
        directive("text", "No graphical installer", "Nobody is watching it."),
        directive("eula", "Agree to the licence", "It asks for that. Only some do."),
        directive("skipx", "No desktop", "A server has no need of one."),
        directive("reboot", "When it finishes", "Without it the installer waits.", {
          required: true,
          fields: [
            field("then", "What it does", {
              type: "choice",
              default: "reboot",
              options: options(["reboot", "Restart"], ["poweroff", "Switch off", "For one that is moved first."]),
            }),
          ],
        }),
      ],
    },
    {
      id: "clock",
      label: "Clock",
      directives: [
        directive("timezone", "Time zone", "A machine’s own is in timezone.", {
          fields: [
            field("zone", "Time zone", { default: '{{ timezone | default("UTC") }}', own: ownOf("timezone", "UTC") }),
            field("utc", "Its clock is in UTC", { type: "boolean", default: "true" }),
          ],
        }),
      ],
    },
    {
      id: "network",
      label: "Network",
      directives: [
        directive("hostname", "Hostname", "What it is called on the network.", {
          fields: [field("name", "Hostname", { empty: "What its page says", optional: true })],
        }),
      ],
    },
    {
      id: "partitioning",
      label: "Disk",
      directives: [
        directive("filesystem", "File system", "What the root partition has.", { fields: [FILESYSTEM] }),
        directive("autopart", "Partitions", "One that fills the disk.", {
          fields: [
            field("separate_boot", "A /boot of its own", { type: "boolean", default: "false" }),
            field("boot_size", "Its size", { unit: "MB", default: "1024", when: { separate_boot: "true" } }),
            field("swap", "Swap", {
              type: "choice",
              default: "none",
              options: options(["none", "None"], ["2048", "2 GB"]),
            }),
            FILESYSTEM,
          ],
        }),
      ],
    },
    {
      id: "accounts",
      label: "Accounts",
      directives: [
        directive("rootpw", "With a password", "The hash is in `root_password_crypted`.", {
          question: "Root signs in",
          hint: "Each machine has its own.",
          required: true,
          fields: [
            field("password", "Password", {
              default: "{{ root_password_crypted }}",
              own: {
                ...ownOf("root_password_crypted", ""),
                before: "{{ root_password_crypted }}",
                after: "",
                alone: true,
              },
              empty: "None",
            }),
          ],
        }),
        directive("rootpw-locked", "Only by key", "The keys are in root_authorized_keys.", {
          question: "Root signs in",
          hint: "There is no password at all.",
          required: true,
          instead_of: "rootpw",
        }),
        directive("user", "Another account", "One local account.", {
          repeatable: true,
          fields: [
            field("name", "Username", { default: "admin", help: "In small letters." }),
            field("groups", "Its groups", { type: "words", optional: true }),
          ],
        }),
      ],
    },
    {
      id: "packages",
      label: "Packages",
      directives: [
        directive("packages", "Packages", "What the machine is built with.", {
          fields: [field("names", "Which", { type: "words", default: "openssh-server" })],
        }),
        directive("bootloader", "Kernel options", "For the installed system.", {
          fields: [field("args", "Kernel options", { type: "arguments", optional: true })],
        }),
      ],
    },
    {
      id: "scripts",
      label: "After the install",
      directives: [
        directive("post", "What runs then", "From the top to the bottom.", {
          fields: [
            field("scripts", "What runs then", {
              type: "snippets",
              default: '{% include "ssh-authorized-keys" %}\n{% include "disk-tuning" %}',
            }),
          ],
        }),
      ],
    },
  ],
};
export const NOTHING_KNOWN: FormatInFull = { id: "other", choices: [], sections: [], placed: [] };

// ---- how it reads and writes a file in it, which is a made-up way: each setting is a line of its own, with its answers in
//      brackets, as in user name=[ops] groups=[wheel¦audio]. A line that begins with also belongs to a setting elsewhere.

export const RACKS = `# A file for the racks, meant to be read
# and changed.

### How it installs ###
# Nobody is watching it,
# so it asks nothing.
text
eula
skipx
reboot then=[reboot]

### Clock ###
timezone zone=[{{ timezone | default("UTC") }}] utc=[true]

### Accounts ###
rootpw password=[{{ root_password_crypted }}]
{% if user_password_crypted %}
user name=[ops] groups=[wheel]
{% endif %}

### After the install ###
post scripts=[{% include "ssh-authorized-keys" %}¦systemctl enable chronyd]
`;

const ANSWER = /(\w+)=\[(.*?)\](?= \w+=\[|$)/g;
const written = (id: string, values: Values): string =>
  [id, ...Object.entries(values).map(([name, value]) => `${name}=[${value.replaceAll("\n", "¦")}]`)].join(" ");
const KNOWN = new Map(
  KICKSTART.sections.flatMap((section) => section.directives.map((one) => [one.id, { section, one }] as const)),
);

function read(body: string, problems: Problem[]): Reading {
  const settings: Said[] = [];
  const parts: PartOfText[] = [];
  const [notes, byHand]: [Lines[], Lines[]] = [[], []];
  const goesOn = (all: Lines[], line: number): void => {
    const last = all.at(-1);
    if (last?.to === line - 1) last.to = line;
    else all.push({ from: line, to: line });
  };
  let within: Said["within"] = null;
  body.split("\n").forEach((words, i) => {
    const line = i + 1;
    const title = /^### (.+) ###$/.exec(words)?.[1];
    const [, first = "", id = "", rest = ""] = /^(also )?([a-z-]+)( .*)?$/.exec(words) ?? [];
    const known = KNOWN.get(id);
    if (title || !parts.length) {
      const its = KICKSTART.sections.filter(({ label }) => label === title);
      const about = { title: title ?? "About this file", heading: title ? 1 : 0, section: its[0]?.id ?? "" };
      parts.push({ ...about, from: line, to: line, offers: its.map((section) => section.id) });
    } else if (words) parts.at(-1)!.to = line;
    if (/^{% (if|else|endif)/.test(words)) {
      const says = /^{% if (.+) %}$/.exec(words)?.[1];
      within = says ? { word: "if", says, line } : words === "{% else %}" ? { ...within!, word: "else" } : null;
    } else if (known && first && settings.some(isOf(id))) settings.find(isOf(id))!.lines.push({ from: line, to: line });
    else if (known && !first) {
      const answers = [...rest.matchAll(ANSWER)].map(([, name, value]) => [name!, value!.replaceAll("¦", "\n")]);
      const values = answers.length || !known.one.fields.length ? (Object.fromEntries(answers) as Values) : null;
      settings.push({ id, lines: [{ from: line, to: line }], values, within });
    } else if (/^#(?!##)/.test(words)) goesOn(notes, line);
    else if (words && !title) goesOn(byHand, line);
  });
  parts.forEach((part, i) => (part.to = parts[i + 1] ? parts[i + 1]!.from - 1 : part.to));
  return { settings, parts, notes, by_hand: byHand, problems, unreadable: false };
}
const isOf = (id: string) => (said: Said) => said.id === id;
const isAt = (line: number) => (said: Said) => said.lines.some(({ from, to }) => from <= line && line <= to);
const changed = (body: string, edit: Edit): Edited => ({ ...edit, reading: read(edited(body, edit), []) });

// reading reads a file, in which these are the problems.
export const reading =
  (...problems: Problem[]) =>
  (sent: unknown): Reading =>
    read((sent as { body: string }).body, problems);

// place says a setting anew in the line where it is, or puts one in at the end of its part.
export function place(sent: unknown): Edited {
  const {
    body,
    directive: id,
    line,
    values,
  } = sent as { body: string; directive: string; line?: number; values?: Values };
  const {
    section: { label },
    one: { fields },
  } = KNOWN.get(id)!;
  const { settings, parts } = read(body, []);
  const said = line === undefined ? undefined : settings.find(isAt(line));
  const usual = Object.fromEntries(fields.map((one) => [one.name, one.default]));
  const words = written(id, { ...usual, ...(said?.id === id && said.values), ...values });
  if (said) return changed(body, { line: line!, remove: 1, lines: [words], found: line! });
  const part = parts.find(({ title }) => title === label);
  const lines = body.split("\n");
  if (!part)
    return changed(body, {
      line: lines.length,
      remove: 0,
      lines: ["", `### ${label} ###`, words],
      found: lines.length + 2,
    });
  const after = lines.findLastIndex((one, i) => i < part.to && one) + 2;
  return changed(body, { line: after, remove: 0, lines: [words], found: after });
}
export function takeOut(sent: unknown): Edited {
  const { body, line } = sent as { body: string; line: number };
  return changed(body, { line, remove: 1, lines: [], found: line });
}

export const problem = (title: string, more: Partial<Problem> = {}): Problem => ({
  title,
  more: "",
  line: 0,
  also: 0,
  stops: false,
  mend: "",
  fix: null,
  ...more,
});
export const filled = (more: Partial<Filled>): Filled => ({
  text: "",
  error: "",
  line: 0,
  snippet: "",
  filled: [],
  ...more,
});

// ---- the pages

export const READ = "POST /formats/kickstart/read";
export const PLACE = "POST /formats/kickstart/place";
export const TAKE_OUT = "POST /formats/kickstart/take-out";

export async function open(address: string, more: Record<string, Answer> = {}): Promise<Opened> {
  // Nothing is ever drawn here. What waits for that goes on with whatever else waits.
  vi.stubGlobal("requestAnimationFrame", (go: FrameRequestCallback) => window.setTimeout(go, 0, 0));
  return openApp(address, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /templates": { items: [inList(ROCKY)] },
    "GET /templates/3": ROCKY,
    "GET /snippets": { items: [KEYS] },
    "GET /snippets/6": KEYS,
    "GET /formats/kickstart": KICKSTART,
    "GET /formats/other": NOTHING_KNOWN,
    "GET /templates/3/variables": {},
    [READ]: reading(),
    [PLACE]: place,
    [TAKE_OUT]: takeOut,
    "POST /formats/any/read": reading(),
    "POST /formats/other/read": { ...reading()({ body: "" }), parts: [] },
    ...more,
  });
}

// openRacks opens a file that has a bit of everything in it (RACKS), or another in its place.
export const openRacks = (more: Record<string, Answer> = {}, file: Partial<TemplateInFull> = {}): Promise<Opened> =>
  open("/templates/rhel-kickstart", { "GET /templates/3": { ...ROCKY, body: RACKS, ...file }, ...more });

// openLines does so too, and has each of its parts as its lines.
export async function openLines(more?: Record<string, Answer>, file?: Partial<TemplateInFull>): Promise<Opened> {
  const page = await openRacks(more, file);
  for (const form of page.app.findAll(".nb-cut-form")) await button(page, `${form.attributes("aria-label")} as code`);
  return page;
}

// button presses one by what it is called, which is more than it shows where several look alike.
export async function button(page: Opened, name: string, nth = 0): Promise<void> {
  const called = page.app
    .findAll("button")
    .filter((one) => (one.attributes("aria-label") ?? plain(one.text())) === name && one.isVisible());
  if (!called[nth]) throw new Error(`there is no button ${name} in: ${page.app.text()}`);
  (called[nth].element as HTMLElement).focus();
  (called[nth].element as HTMLElement).click();
  await settled();
}
export async function choose(page: Opened, label: string, option: string): Promise<void> {
  const select = page.field(label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await settled();
}

// pause lets as much time go by as somebody takes who stops writing to think.
export async function pause(): Promise<void> {
  await vi.advanceTimersByTimeAsync(500);
  await settled();
}

export const editorOf = (page: Opened): EditorView =>
  EditorView.findFromDOM(page.app.get<HTMLElement>(".cm-editor").element)!;
export const textOf = (page: Opened): string => editorOf(page).state.doc.toString();
export function cursor(page: Opened): [line: number, column: number] {
  const { doc, selection } = editorOf(page).state;
  const { number, from } = doc.lineAt(selection.main.head);
  return [number, selection.main.head - from + 1];
}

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
