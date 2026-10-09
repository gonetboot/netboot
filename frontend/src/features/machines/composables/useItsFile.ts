// SPDX-License-Identifier: Apache-2.0

import { computed, type ComputedRef } from "vue";

import type { AnswerFile, BootEntry, ItsFile } from "@/api/types";
import type { GroupOfThem } from "@/features/machines/api";
import { asAbove } from "@/features/machines/words";
import { answersOf } from "@/utils/answers";

interface Chosen {
  files: AnswerFile[] | undefined; // once they are known
  saved: AnswerFile | null | undefined; // that the machine has itself, which is known before them
  file: number; // that is named for the machine itself, and 0 for none
  entry: BootEntry | undefined; // what it boots
  group: GroupOfThem | undefined;
}

// useItsFile is which file answers the installer of a machine, while somebody chooses that and what it boots.
export function useItsFile(of: () => Chosen): {
  own: ComputedRef<AnswerFile | undefined>;
  its: ComputedRef<Omit<ItsFile, "from"> | null>; // its own, or the one that it gets otherwise
  none: ComputedRef<string>; // what the choice to name none for it is called
  asks: ComputedRef<boolean>; // whether there is something to choose. One that does nothing can be taken away.
} {
  const own = computed(() => {
    const { files, saved, file } = of();
    return files?.find(({ id }) => id === file) ?? (saved?.id === file ? saved : undefined);
  });
  return {
    own,
    its: computed(() => {
      const { entry, group } = of();
      return answersOf(entry, { group, own: own.value }) ?? (own.value ? { ...own.value, wrong: "" } : null);
    }),
    none: computed(() => {
      const { entry, group } = of();
      return asAbove(answersOf(entry, { group }), entry);
    }),
    asks: computed(() => {
      const { file, entry } = of();
      return file > 0 || (!!entry && entry.reads !== null);
    }),
  };
}
