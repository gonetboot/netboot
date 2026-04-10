// SPDX-License-Identifier: Apache-2.0

import { ref, type Ref } from "vue";

export interface Drop {
  over: Ref<boolean>; // somebody holds a file over it
  on: Record<"dragover" | "dragleave" | "drop", (event: DragEvent) => void>; // what a window listens to
}

// useDrop takes a file that somebody drops anywhere on a window. A browser would leave the page to open it. Words that are
// dragged into a field are left alone.
export function useDrop(take: (file: File) => void): Drop {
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
        const file = event.dataTransfer?.files[0];
        if (!file) return;
        event.preventDefault();
        take(file);
      },
    },
  };
}
