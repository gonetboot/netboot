// SPDX-License-Identifier: Apache-2.0

import type { Machine, Named } from "@/api/types";
import type { Change } from "@/components/AskWindow.vue";
import type { Group } from "@/features/groups/api";
import type { Plan } from "@/features/groups/plan";
import { count, some } from "@/utils/words";

// Asking is what is said before all machines of a group install what they boot, over their disks, or start what only starts.
export interface Asking {
  button: string; // which opens the window
  title: string;
  why: string;
  act: string;
  will: Change[];
}
export const askingOf = (group: Group, plan: Plan): Asking =>
  plan.installs ? toInstall(group, plan) : toStart(group, plan);

function toInstall(group: Group, { asked, boots, left }: Plan): Asking {
  const { who, whom, all, when } = called(asked, group);
  const again = asked.some(({ installed_at }) => installed_at) ? " again" : "";
  return {
    button: `Install ${say(group.machines, "it", "all")}${again}…`,
    title: `Install ${whom}${again}?`,
    why: `${who("install")} from the start ${when}.${busy(asked, "starts over", "start over")}`,
    act: `Install ${all}${again}`,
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

function toStart(group: Group, { asked, boots, left }: Plan): Asking {
  const { who, whom, all, when } = called(asked, group);
  const system = boots.length === 1 ? boots[0]!.name : "what they boot";
  return {
    button: `Start ${system}${say(group.machines, "", " on all")}…`,
    title: `Start ${system} on ${whom}?`,
    why: `${who("start")} it ${when}.${busy(asked, "gives that up", "give that up")}`,
    act: `Start ${all}`,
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

// ---- the parts of it, for one machine and for several

const say = (machines: Named[], one: string, several: string): string => (machines.length === 1 ? one : several);
const names = (machines: Named[]): string => some(machines.map(({ name }) => name));

// asItIs says that machines are left alone.
export const asItIs = (machines: Named[]): string =>
  `${names(machines)} ${say(machines, "stays as it is", "stay as they are")}`;

interface Called {
  who: (does: string) => string;
  whom: string;
  all: string;
  when: string;
}

// called is how those are spoken of that are asked: one by its name, and otherwise all of them, or so many.
function called(asked: Machine[], { name, machines }: Group): Called {
  const n = asked.length.toLocaleString("en-US");
  if (asked.length > 1 && asked.length < machines.length)
    return {
      who: (does) => `${n} machines in ${name} ${does}`,
      whom: `${n} of ${machines.length.toLocaleString("en-US")}`,
      all: n,
      when: "the next time they boot",
    };
  const one = say(asked, asked[0]!.name, "");
  return {
    who: (does) => `${one || `Every machine in ${name}`} ${does}s`,
    whom: one || `all ${n}`,
    all: one ? "it" : "all",
    when: "the next time it boots",
  };
}

const ofThem = (machines: Machine[], boots: Plan["boots"]): string =>
  boots.length === 1
    ? say(machines, "It", "They")
    : say(machines, machines[0]!.name, machines.length.toLocaleString("en-US"));

function busy(asked: Machine[], one: string, several: string): string {
  const now = asked.filter(({ state }) => state === "booting" || state === "installing");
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
  const now = asked.every(({ state }) => state !== "ready"); // which is to boot from the network already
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
