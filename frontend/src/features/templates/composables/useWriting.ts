// SPDX-License-Identifier: Apache-2.0

import { computed, nextTick, ref, watch, type ComputedRef, type Ref } from "vue";

import { ApiError } from "@/api/http";
import { useDraft } from "@/composables/useDraft";
import type { SnippetFormat } from "@/content/formats";
import { changeFile, type FileInFull, type Files, type Kind } from "@/features/templates/api";
import { useToastsStore } from "@/stores/toasts";
import { changedLines, type Changed } from "@/utils/lines";
import { count, listed } from "@/utils/words";

export interface Written {
  name: string;
  format: SnippetFormat;
  comment: string;
  body: string;
}
export const DETAILS = ["name", "format", "comment"] as const;
const MOST = 2_000; // lines. With more that are new, a colour on each says nothing any more

export interface Writing {
  draft: Ref<Written>;
  saved: ComputedRef<Written>;
  changed: ComputedRef<boolean>;
  lines: ComputedRef<Changed>; // of the text
  news: ComputedRef<number[]>; // those of them to be marked
  what: ComputedRef<string>; // was changed: 3 lines and its name
  fields: Ref<Readonly<Record<string, string>>>; // what the server found wrong with each
  saving: Readonly<Ref<boolean>>;
  save: () => Promise<void>;
  undo: () => void;
  // Somebody else has saved the file since. It is for whoever writes here to say whose is to stay.
  overtaken: Ref<boolean>;
  saveOver: () => Promise<void>;
}

// useWriting is what somebody makes of a file until they save it. The page has the file as it is saved (file), and is told
// when that is another (keep), or to read it again.
//
// Two people can have the same one open. Whoever saves it second is told, with what the first has saved, and nothing that
// they wrote is lost.
export function useWriting<K extends Kind>(
  kind: K,
  file: () => Files[K],
  keep: (saved: Files[K]) => void,
  read: () => Promise<void>,
): Writing {
  const toasts = useToastsStore();
  const saved = computed(() => written(file()));

  // What was saved when they began. A change says so, and the server refuses it when that is not so any more.
  const from = ref(file().version);
  const form = useDraft<Written>(
    () => saved.value,
    async (changes) => {
      try {
        const now = await changeFile(kind, file().id, { ...changes, version: from.value });
        from.value = now.version;
        keep(now);
        return written(now);
      } catch (e) {
        if (e instanceof ApiError && e.code === "conflict") await read();
        throw e;
      }
    },
  );
  const { draft, fields } = form;
  const changed = computed(() => form.changed.value > 0);
  const behind = computed(() => changed.value && from.value !== file().version);
  const overtaken = ref(false);
  watch([file, changed], () => {
    if (!changed.value) from.value = file().version;
    overtaken.value = behind.value;
  });

  async function save(): Promise<void> {
    if (!changed.value || form.saving.value) return;
    if (!behind.value) {
      if (await form.save()) return toasts.done("Saved.");
      await nextTick(); // what was read after a refusal is on the page then
    }
    if (behind.value) overtaken.value = true;
    else if (changed.value && !DETAILS.some((name) => fields.value[name]))
      toasts.failed("It is not saved.", fields.value.body ?? form.error.value);
  }

  function saveOver(): Promise<void> {
    from.value = file().version;
    overtaken.value = false;
    return save();
  }

  const lines = computed(() => changedLines(saved.value.body, draft.value.body));
  const news = computed(() => (lines.value.lines.length > MOST ? [] : lines.value.lines));
  const what = computed(() => {
    const details = DETAILS.filter((name) => draft.value[name] !== saved.value[name]).map((name) => `its ${name}`);
    return listed([...(lines.value.count ? [count(lines.value.count, "line")] : []), ...details]);
  });

  return {
    draft,
    saved,
    changed,
    lines,
    news,
    what,
    fields,
    saving: form.saving,
    save,
    undo: form.undo,
    overtaken,
    saveOver,
  };
}

// A file can come from a system that ends its lines in another way. The editor knows only the one.
const written = ({ name, format, comment, body }: FileInFull): Written => ({
  name,
  format,
  comment,
  body: body.replace(/\r\n?/g, "\n"),
});
