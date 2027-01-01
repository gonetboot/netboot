// SPDX-License-Identifier: Apache-2.0

import type {
  Directive,
  FormatInFull,
  Lines,
  PartOfText,
  Problem,
  Reading,
  Said,
  Section,
} from "@/features/templates/api";

// What a file says and what else it could, part by part, for a page that has a form for each.

// Setting is something that a file can say: a directive, or several of which it has one, as the address that is either on
// the page of a machine or handed out by DHCP.
export interface Setting {
  id: string; // of the first of its ways
  name: string;
  section: Section;
  ways: Directive[];
}

// Row is a setting that a file has.
export interface Row {
  key: string; // the same for as long as none of those before it goes that are like it
  setting: Setting;
  way: Directive;
  said: Said;
}

export interface Part extends PartOfText {
  key: string;
  rows: Row[]; // what it says
  goes: Row[]; // what is said elsewhere, and has some lines here too
  byHand: Lines[];
  missing: Setting[]; // what else it could say
  problems: Problem[]; // what is wrong in it, or missing from it
}

export interface View {
  settings: Setting[]; // all that a file can say
  rows: Row[];
  parts: Part[];
  notes: Lines[];
  rest: Setting[]; // what it could say too, for which it has no part yet
  amiss: Problem[]; // what is missing from that, or wrong with the file as a whole
}

function settingsOf({ sections }: FormatInFull): Setting[] {
  const all = new Map<string, Setting>();
  for (const section of sections) {
    for (const directive of section.directives) {
      const first = all.get(directive.instead_of);
      if (first) first.ways.push(directive);
      else {
        const name = directive.question || directive.label;
        all.set(directive.id, { id: directive.id, name, section, ways: [directive] });
      }
    }
  }
  return [...all.values()];
}

export const isIn = ({ from, to }: Lines, line: number): boolean => line >= from && line <= to;
export const isOf = ({ said }: Row, line: number): boolean => said.lines.some((some) => isIn(some, line));
export const isAbout = ({ ways }: Setting, directive: string): boolean => ways.some(({ id }) => id === directive);

// viewOf is a text as the server has read it. There is always a part, also where nobody knows what a file like it can say.
export function viewOf(format: FormatInFull, body: string, reading: Reading): View {
  const settings = settingsOf(format);
  const rows: Row[] = [];
  const seen = new Map<Setting, number>();
  for (const said of reading.settings) {
    const setting = settings.find((one) => isAbout(one, said.id))!;
    const n = (seen.get(setting) ?? 0) + 1;
    seen.set(setting, n);
    rows.push({ key: `${setting.id} ${n}`, setting, way: setting.ways.find(({ id }) => id === said.id)!, said });
  }
  const open = settings.filter(
    (setting) => setting.ways.some(({ offered }) => offered) && (!seen.has(setting) || setting.ways[0]!.repeatable),
  );

  const titles = new Map<string, number>();
  const all: PartOfText[] = reading.parts.length
    ? reading.parts
    : [{ title: "The file", from: 1, to: body.split("\n").length, heading: 0, section: "", offers: [] }];
  const parts = all.map((part): Part => {
    const n = (titles.get(part.title) ?? 0) + 1;
    titles.set(part.title, n);
    const offers = ({ section }: Setting): boolean => part.offers.includes(section.id);
    return {
      ...part,
      key: `${part.title} ${n}`,
      rows: rows.filter(({ said }) => isIn(part, said.lines[0]!.from)),
      goes: rows.filter(
        ({ said: { lines } }) => !isIn(part, lines[0]!.from) && lines.some(({ from }) => isIn(part, from)),
      ),
      byHand: reading.by_hand.filter(({ from }) => isIn(part, from)),
      missing: open.filter(offers),
      problems: reading.problems.filter(({ line, mend }) =>
        line ? isIn(part, line) : settings.some((setting) => offers(setting) && isAbout(setting, mend)),
      ),
    };
  });
  return {
    settings,
    rows,
    parts,
    notes: reading.notes,
    rest: open.filter(({ section }) => !all.some(({ offers }) => offers.includes(section.id))),
    amiss: reading.problems.filter((problem) => !parts.some(({ problems }) => problems.includes(problem))),
  };
}

// isPlain is whether there is nothing to a setting but that a file has it.
export const isPlain = ({ ways: [way, ...others] }: Setting): boolean =>
  !others.length && !way!.fields.length && !way!.hint && !way!.repeatable;

// names is the answer of a field with several, one to a line each.
export const names = (answer: string): string[] => answer.split("\n").filter((name) => name.trim());
