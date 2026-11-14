// SPDX-License-Identifier: Apache-2.0

import { ref, type Ref } from "vue";

export interface Drop {
  over: Ref<boolean>; // somebody holds a file over it
  on: Record<"dragover" | "dragleave" | "drop", (event: DragEvent) => void>; // what a window listens to
}

// useDrop takes what somebody drops anywhere on a window, which can be several files at once. A browser would leave the
// page to open them. Words that are dragged into a field are left alone.
export function useDrop(take: (...files: File[]) => void): Drop {
  const over = ref(false);
  return {
    over,
    on: {
      dragover(event) {
        if (!event.dataTransfer?.types.includes("Files")) return;
        event.preventDefault();
        over.value = true;
      },
      dragleave: () => (over.value = false),
      drop(event) {
        over.value = false;
        const files = [...(event.dataTransfer?.files ?? [])];
        if (!files.length) return;
        event.preventDefault();
        take(...files);
      },
    },
  };
}
