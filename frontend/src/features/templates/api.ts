// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Named } from "@/api/types";
import type { Format, SnippetFormat } from "@/content/formats";

// Answer files, and the snippets that several of them share. Everybody may look at them, and operators write them.

// ---- the files that are kept here

interface Kept<F> extends Named {
  comment: string;
  format: F;
  starter: string; // which of the files it was that Netboot comes with, if any
  as_it_came: boolean; // and that nobody has changed it, so a new version of Netboot updates it
  updated_at: string;
}
// What is only sent of one by itself.
interface Whole {
  body: string;
  version: string; // of what is saved, for a change to say what it was made from
}

export interface Template extends Kept<Format> {
  system: string; // whose installer reads it, by the name of a picture, and nothing where nobody can say
  boot_entries: (Named & { icon: string })[]; // that come with it
  groups: Named[]; // that have it in place of what their machines would get otherwise
  machines: Named[]; // that have it for themselves
}
export interface TemplateInList extends Template {
  beginning: string; // a few of its lines, each cut off where a card has no more room
}
export interface TemplateInFull extends Template, Whole {
  written_for: Named[]; // the machines that get it, whoever has chosen it for them
}

export interface Includer extends Named {
  kind: "template" | "snippet" | "boot_entry" | "group" | "machine";
  format: SnippetFormat | "";
  system: string;
}
export interface Snippet extends Kept<SnippetFormat> {
  for_windows: boolean; // Windows PE runs it, so no file has to include it
  included_by: Includer[];
}
export interface SnippetInFull extends Snippet, Whole {}

// Much is the same for both kinds of file.
export interface Files {
  template: TemplateInFull;
  snippet: SnippetInFull;
}
export type Kind = keyof Files;
export type FileInFull = Files[Kind];

const items = <T>({ items }: { items: T[] }): T[] => items;
export const getTemplates = (): Promise<TemplateInList[]> =>
  call<{ items: TemplateInList[] }>("GET", "/templates").then(items);
export const getTemplate = (id: number): Promise<TemplateInFull> => call("GET", `/templates/${id}`);
export const getSnippets = (): Promise<Snippet[]> => call<{ items: Snippet[] }>("GET", "/snippets").then(items);
export const getSnippet = (id: number): Promise<SnippetInFull> => call("GET", `/snippets/${id}`);

// What is left out stays as it is, and is empty in a new one.
export interface FileRequest {
  name?: string;
  comment?: string;
  format?: SnippetFormat;
  body?: string;
  version?: string; // that a change was made from. It is refused if something else has been saved since
}
export type Values = Record<string, string>;

const PATHS: Record<Kind, string> = { template: "/templates", snippet: "/snippets" };

// A new template without a body begins as files of its format do, made from what was chosen.
export const addFile = <K extends Kind>(kind: K, wanted: FileRequest & { choices?: Values }): Promise<Files[K]> =>
  call("POST", PATHS[kind], wanted);
export const changeFile = <K extends Kind>(kind: K, id: number, changes: FileRequest): Promise<Files[K]> =>
  call("PATCH", `${PATHS[kind]}/${id}`, changes);
export const deleteFile = (kind: Kind, id: number): Promise<void> => call("DELETE", `${PATHS[kind]}/${id}`);

// ---- the files that Netboot comes with

export interface Starter {
  name: string;
  comment: string;
  format: SnippetFormat;
  system: string;
  // As it came, changed by somebody, deleted, or kept out by something else that has its name.
  state: "here" | "changed" | "gone" | "kept_out";
  id: number | null; // of what it is here, or of what keeps it out
}
export interface Starters {
  templates: Starter[];
  snippets: Starter[];
}
export const getStarters = (): Promise<Starters> => call("GET", "/starters");
export const getStarterText = (name: string): Promise<string> =>
  call<{ body: string }>("GET", `/starters/${name}`).then(({ body }) => body);
// Puts in those that are gone, with the snippets that they need.
export const putBack = (names: string[]): Promise<Starters> => call("POST", "/starters", { names });

// ---- help with a text that somebody is writing, whatever is saved

// Own is how a file says that each machine has its own of something: by a variable, with what the others get between before
// and after. Where there is nothing for those, it is before alone.
export interface Own {
  variable: string;
  before: string;
  otherwise: string;
  after: string;
  alone: boolean;
}
export interface Field {
  name: string;
  label: string;
  help: string;
  empty: string; // what it comes to when nothing is in it
  unit: string;
  // Words and arguments are names, one to a line. In arguments a comma is a part of one. Snippets are lines of the file.
  type: "text" | "boolean" | "choice" | "words" | "arguments" | "snippets";
  default: string;
  optional: boolean; // it can be left empty
  options: { value: string; name: string; says: string }[];
  when: Values | null; // what others have to say for it to be asked at all
  own: Own | null;
  shared: boolean; // it is one answer with that of the same name elsewhere
}
export interface Directive {
  id: string;
  label: string;
  question: string; // of which this is one answer, and others are those that go in its place (instead_of)
  hint: string; // what it comes to, in a few words
  description: string;
  required: boolean; // no install gets past a file without it
  repeatable: boolean; // a file can have several
  instead_of: string;
  offered: boolean; // or else it is only known where a file has it
  fields: Field[];
}
export interface Section {
  id: string;
  label: string;
  directives: Directive[];
}
export interface FormatInFull {
  id: SnippetFormat;
  choices: Field[]; // that a new file is made from
  sections: Section[]; // empty where nothing is known of the format
  placed: string[]; // the snippets that a directive puts in as a part of itself, so they are for no other place
}
export const getFormat = (format: SnippetFormat): Promise<FormatInFull> => call("GET", `/formats/${format}`);

export interface Lines {
  from: number; // counted from 1
  to: number;
}
// What to do to a text for it to say something else.
export interface Edit {
  line: number; // the first that goes, or that the new ones come before
  remove: number; // how many go
  lines: string[]; // what comes there
  found: number; // the line that it is on afterwards
}
export interface Problem {
  title: string;
  more: string;
  line: number; // 0 when it is about the whole of it
  also: number; // another line that it is about, or 0
  stops: boolean; // no install gets past it
  mend: string; // the directive that puts it right, if one does
  fix: Edit | null; // or the change that does
}
// What a directive says in a text. It is known by the first of its lines.
export interface Said {
  id: string;
  lines: Lines[]; // it can be in several places
  values: Values | null; // nothing where it is written in a way that no field has an answer for
  within: { word: "if" | "elif" | "else" | "for"; says: string; line: number } | null; // what decides whether it is said
}
export interface PartOfText extends Lines {
  title: string;
  heading: number; // how many lines its heading is on
  section: string;
  offers: string[]; // the sections of which it is the place for what is not there yet
}
export interface Reading {
  settings: Said[];
  parts: PartOfText[]; // one after the other, all of the text
  notes: Lines[]; // which are only there for people
  by_hand: Lines[]; // which no directive knows
  problems: Problem[];
  unreadable: boolean; // nothing can be made of it, and all else is a guess
}
export const readText = (format: SnippetFormat, body: string, signal?: AbortSignal): Promise<Reading> =>
  call("POST", `/formats/${format}/read`, { body }, signal);

export interface Edited extends Edit {
  reading: Reading; // of the text as it is then
}
// Without values it has its defaults. On a line where the text says it already, it stays as it is but for these.
export const placeDirective = (
  format: SnippetFormat,
  body: string,
  directive: string,
  values?: Values,
  line?: number,
): Promise<Edited> => call("POST", `/formats/${format}/place`, { body, directive, values, line });
export const takeOutDirective = (
  format: SnippetFormat,
  body: string,
  directive: string,
  line: number,
): Promise<Edited> => call("POST", `/formats/${format}/take-out`, { body, directive, line });

// A stretch of a filled in text that was not written in the file, and what it was made of: some values, or a snippet.
export interface FilledIn {
  from: number;
  to: number;
  line: number; // of the file, which says so
  names: string[];
  snippet: string;
}
// A template as a machine would be sent it, or why it cannot be.
export interface Filled {
  text: string;
  error: string;
  line: number; // that the mistake is on, or 0
  snippet: string; // that it is in, when it is not in the file itself
  filled: FilledIn[];
}
// Without a machine it is one that is made up.
export const previewTemplate = (
  id: number,
  changes: FileRequest,
  machine: number | undefined,
  signal: AbortSignal,
): Promise<Filled> => call("POST", `/templates/${id}/preview`, { machine_id: machine, changes }, signal);

// What some of the machines have that get a file, by the name that the file asks for it with.
export interface Told {
  value: string;
  hidden: boolean; // there is one, and whoever looks may not read it
  from: "server" | "boot_entry" | "group" | "machine" | "netboot";
  of: string; // the boot entry or the group that says so
  machines: string[];
}
export const getVariables = (id: number): Promise<Record<string, Told[]>> => call("GET", `/templates/${id}/variables`);
