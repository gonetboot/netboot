// SPDX-License-Identifier: Apache-2.0

import type { Machine, Named } from "@/api/types";
import type { Change } from "@/components/AskWindow.vue";
import type { Plan } from "@/features/machines/plan";
import { isInstalling } from "@/utils/machines";
import { count, some } from "@/utils/words";

// Asking is what is said before machines install what they boot, over their disks, or start what only starts.
export interface Asking {
  button: string; // which opens the window
  title: string;
  why: string;
  act: string;
  will: Change[];
}

// askingOf is about one machine, or several that somebody has picked, or all of a group, which is named then.
export function askingOf(machines: Machine[], plan: Plan, group?: string): Asking {
  const spoken = group === undefined ? asPicked(machines, plan.asked) : asAll(machines, plan.asked, group);
  if (!plan.installs) return toStart(spoken, plan);
  const asking = toInstall(spoken, plan);
  const [one, another] = machines;
  return group === undefined && !another && isInstalling(one!) ? { ...asking, ...startsOver(one!) } : asking;
}

// startsOver is about one whose install goes on, mostly because it has failed on its screen and Netboot does not know.
const startsOver = ({ name }: Named): Omit<Asking, "will"> => ({
  button: "Start over…",
  title: `Start over on ${name}?`,
  why:
    "The install that goes on is given up, and it installs from the start the next time it boots. Nothing happens until " +
    "you restart it from the network.",
  act: "Start over",
});

function toInstall({ who, whom, all, when, then }: Spoken, { asked, boots, left }: Plan): Asking {
  const again = asked.some(({ installed_at }) => installed_at) ? " again" : "";
  return {
    button: `Install${all.every}${again}…`,
    title: `Install ${whom}${again}?`,
    why: `${who("install")} from the start ${when}.${then}${busy(asked, "starts over", "start over")}`,
    act: `Install${all.asked}${again}`,
    will: [
      {
        icon: "hdd",
        what: `Everything on ${say(asked, "its disk", "their disks")} goes`,
        more: `The ${say(asked, "installer uses", "installers use")} the whole disk.`,
      },
      ...boots.map(({ name, answers, machines }) => ({
        icon: "arrow-down-short",
        what: `${ofThem(machines, boots)} ${say(machines, "installs", "install")} ${name}`,
        more: answers && `With the answer file ${answers}.`,
      })),
      ...howLong(asked, boots),
      afterwards(asked),
      ...left.map(stays),
    ],
  };
}

function toStart({ who, whom, all, on, when, then }: Spoken, { asked, boots, left }: Plan): Asking {
  const system = boots.length === 1 ? boots[0]!.name : "what they boot";
  return {
    button: `Start ${system}${on}…`,
    title: `Start ${system} on ${whom}?`,
    why: `${who("start")} it ${when}.${then}${busy(asked, "gives that up", "give that up")}`,
    act: `Start${all.asked || " it"}`,
    will: [
      {
        icon: "hdd",
        what: `Nothing on ${say(asked, "its disk", "their disks")} is wiped`,
        more: "What is started installs nothing by itself.",
      },
      ...boots.map(({ name, machines }) => ({
        icon: "arrow-down-short",
        what: `${ofThem(machines, boots)} ${say(machines, "starts", "start")} ${name}`,
        more: "Only that once.",
      })),
      afterwards(asked),
      ...left.map(stays),
    ],
  };
}

// ---- how they are spoken of

interface Spoken {
  who: (does: string) => string; // web01 installs, or all of them install
  whom: string;
  all: { every: string; asked: string }; // after Install, for a group: all that are in it, and those that are asked
  on: string; // the same after what is started
  when: string;
  then: string;
}

// asAll speaks of one by its name, and otherwise of all of a group, or of so many of them.
function asAll(machines: Machine[], asked: Machine[], group: string): Spoken {
  const n = asked.length.toLocaleString("en-US");
  const every = say(machines, " it", " all");
  const on = say(machines, "", " on all");
  if (asked.length > 1 && asked.length < machines.length)
    return {
      who: (does) => `${n} machines in ${group} ${does}`,
      whom: `${n} of ${machines.length.toLocaleString("en-US")}`,
      all: { every, asked: ` ${n}` },
      on,
      when: "the next time they boot",
      then: "",
    };
  const one = say(asked, asked[0]!.name, "");
  return {
    who: (does) => `${one || `Every machine in ${group}`} ${does}s`,
    whom: one || `all ${n}`,
    all: { every, asked: one ? " it" : " all" },
    on,
    when: "the next time it boots",
    then: "",
  };
}

// asPicked has them by their names.
function asPicked(machines: Machine[], asked: Machine[]): Spoken {
  const them = say(asked, "it", "them");
  const of = asked.length < machines.length ? `${asked.length.toLocaleString("en-US")} of ` : "";
  return {
    who: (does) => (machines.length === 1 ? `It ${does}s` : `${names(asked)} ${say(asked, `${does}s`, does)}`),
    whom: say(asked, asked[0]!.name, `${of}${count(machines.length, "machine")}`),
    all: { every: "", asked: "" },
    on: "",
    when: say(asked, "the next time it boots", "the next time they boot"),
    then: ` Nothing happens until you restart ${them} from the network.`,
  };
}

// ---- the parts of it, for one machine and for several

const say = (machines: Named[], one: string, several: string): string => (machines.length === 1 ? one : several);
const names = (machines: Named[]): string => some(machines.map(({ name }) => name));

// asItIs says that machines are left alone.
export const asItIs = (machines: Named[]): string =>
  `${names(machines)} ${say(machines, "stays as it is", "stay as they are")}`;

const ofThem = (machines: Machine[], boots: Plan["boots"]): string =>
  boots.length === 1
    ? say(machines, "It", "They")
    : say(machines, machines[0]!.name, machines.length.toLocaleString("en-US"));

function busy(asked: Machine[], one: string, several: string): string {
  const now = asked.filter(isInstalling);
  const then = say(now, `is installing now, and ${one}`, `are installing now, and ${several}`);
  return now.length ? ` ${names(now)} ${then}.` : "";
}

// howLong goes by the last installs here, and is only said when there were some of all that is installed.
function howLong(asked: Machine[], boots: Plan["boots"]): Change[] {
  const minutes = boots.map((one) => one.minutes).filter((known) => known !== null);
  if (minutes.length < boots.length) return [];
  const [least, most] = [Math.min(...minutes), Math.max(...minutes)];
  const long = `${least < most ? `${least} to ` : ""}${count(most, "minute")}`;
  return [{ icon: "clock", what: `About ${long}${say(asked, "", " each")}`, more: "Going by the last ones here." }];
}

function afterwards(asked: Machine[]): Change {
  const now = asked.every((one) => one.state !== "ready" && !isInstalling(one)); // those boot from the network
  return {
    icon: "check-lg",
    what: `Then ${say(asked, "it boots from its own disk", "they boot from their own disks")}`,
    more: now ? say(asked, "As it does now.", "As they do now.") : undefined,
  };
}

const stays = ({ why, machines }: Plan["left"][number]): Change => ({
  icon: "slash-lg",
  what: asItIs(machines),
  more: why,
});
