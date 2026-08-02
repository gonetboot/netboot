// SPDX-License-Identifier: Apache-2.0

import { computed, onMounted, watch, type ComputedRef, type Ref } from "vue";

import type { Pill } from "@/components/BasePills.vue";
import { useAction } from "@/composables/useAction";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad, type Load } from "@/composables/useLoad";
import type { EventKind } from "@/content/events";
import { getEvents, type Part } from "@/features/overview/api";

const AT_ONCE = 50;

// Which of it somebody looks at. The address keeps that.
interface Shows {
  name: string;
  word?: string; // in the address
  kinds: EventKind[]; // none for all of them
  none: string; // what to say when there are none
}
const EVERYTHING: Shows = { name: "Everything", kinds: [], none: "Nothing has happened yet" };
const OF_MACHINES: Shows[] = [
  EVERYTHING,
  { name: "Installs", word: "installs", kinds: ["started", "finished", "stopped"], none: "Nothing was installed" },
  { name: "Stopped", word: "stopped", kinds: ["stopped"], none: "Nothing has stopped" },
];
const STRANGERS: Shows = {
  name: "Asked to boot",
  word: "asked",
  kinds: ["stranger"],
  none: "Only machines that you know have asked",
};

interface Shown extends Part {
  shows: Shows;
}

export interface Events {
  events: Load<Shown>;
  pills: ComputedRef<Pill[]>;
  nothing: ComputedRef<boolean>; // has happened at all
  earlier: () => Promise<boolean>; // reads what was before that
  busy: Ref<boolean>;
  error: Ref<string>;
}

// useEvents is what happened to all machines, or to those in a group: the newest of it, which is read again and again, and
// as much of what was before as somebody has asked for.
export function useEvents(group?: string): Events {
  const all = group ? OF_MACHINES : [...OF_MACHINES, STRANGERS];
  const word = useAsked("show");
  const shows = computed(() => all.find((one) => one.word === word.value) ?? EVERYTHING);
  const pills = computed(() =>
    all.map((one) => ({ to: { query: { show: one.word } }, name: one.name, on: one === shows.value })),
  );

  const events: Load<Shown> = useLoad(async () => {
    const asked = shows.value;
    const newest = await getEvents({ kinds: asked.kinds, group, limit: AT_ONCE });
    return together(events.data.value, { ...newest, shows: asked });
  });
  onMounted(events.load);
  useKeepUp(events.load, 10);
  watch(shows, events.load);
  const nothing = computed(() => events.data.value?.shows === EVERYTHING && !events.data.value.items.length);

  const { run, busy, error } = useAction(async () => {
    const before = events.data.value!; // there is a button for this only while there is more
    const part = await getEvents({ kinds: before.shows.kinds, group, limit: AT_ONCE, before: before.next! });
    const now = events.data.value!;
    if (now.shows !== before.shows || now.next !== before.next) return; // it began anew meanwhile
    events.data.value = { ...now, items: [...now.items, ...part.items], next: part.next };
  });

  return { events, pills, nothing, earlier: run, busy, error };
}

// together puts the newest events before those that are shown already. When so much has happened that there are some in
// between which nobody has read, it begins anew. A machine is the same in all that happened to it, as it is now.
function together(shown: Shown | undefined, newest: Shown): Shown {
  if (shown?.shows !== newest.shows || !newest.next) return newest;
  const oldest = newest.items.at(-1)!;
  if (!shown.items.length || shown.items[0]!.id < oldest.id) return newest;
  const now = new Map(newest.items.map(({ machine }) => [machine?.id, machine]));
  const rest = shown.items
    .filter(({ id }) => id < oldest.id)
    .map((event) => ({ ...event, machine: now.get(event.machine?.id) ?? event.machine }));
  return rest.length ? { ...shown, items: [...newest.items, ...rest] } : newest;
}
