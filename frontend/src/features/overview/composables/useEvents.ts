// SPDX-License-Identifier: Apache-2.0

import type { Ref } from "vue";

import { useAction } from "@/composables/useAction";
import { useLoad, type Load } from "@/composables/useLoad";
import type { EventKind } from "@/content/events";
import { getEvents, type Part } from "@/features/overview/api";

const AT_ONCE = 50;

interface Shown extends Part {
  kinds: EventKind[];
}

// useEvents is what happened, of the kinds that somebody looks at: the newest of it, which is read again and again, and as
// much of what was before as they have asked for.
export function useEvents(kinds: () => EventKind[]): {
  events: Load<Shown>;
  earlier: () => Promise<boolean>;
  busy: Ref<boolean>;
  error: Ref<string>;
} {
  const events: Load<Shown> = useLoad(async () => {
    const asked = kinds();
    const newest = await getEvents(asked, AT_ONCE);
    return together(events.data.value, { ...newest, kinds: asked });
  });

  const { run, busy, error } = useAction(async () => {
    const before = events.data.value!;
    const part = await getEvents(before.kinds, AT_ONCE, before.next!); // there is a button for it only while there is more
    const now = events.data.value!;
    if (now.kinds !== before.kinds || now.next !== before.next) return; // it began anew meanwhile
    events.data.value = { ...now, items: [...now.items, ...part.items], next: part.next };
  });

  return { events, earlier: run, busy, error };
}

// together puts the newest events before those that are shown already. When so much has happened that there are some in
// between which nobody has read, it begins anew. A machine is the same in all that happened to it, as it is now.
function together(shown: Shown | undefined, newest: Shown): Shown {
  if (shown?.kinds !== newest.kinds || !newest.next) return newest;
  const oldest = newest.items.at(-1)!;
  if (shown.items[0]!.id < oldest.id) return newest;
  const now = new Map(newest.items.map(({ machine }) => [machine?.id, machine]));
  const rest = shown.items
    .filter(({ id }) => id < oldest.id)
    .map((event) => ({ ...event, machine: now.get(event.machine?.id) ?? event.machine }));
  return rest.length ? { ...shown, items: [...newest.items, ...rest] } : newest;
}
