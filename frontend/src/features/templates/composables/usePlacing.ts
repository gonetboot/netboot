// SPDX-License-Identifier: Apache-2.0

import { useAction } from "@/composables/useAction";
import { placeDirective, type Edit, type Values } from "@/features/templates/api";
import type { Written } from "@/features/templates/composables/useWriting";
import { useToastsStore } from "@/stores/toasts";

interface Editor {
  put: (edit: Edit) => void;
  show: (line: number) => void;
}

export interface Placing {
  text: () => string; // that they go into
  where: (directive: string, signal: AbortSignal) => Promise<number>; // one would go, by its line
  show: Editor["show"];
  put: (directive: string, values?: Values) => Promise<void>;
  add: (directive: string) => Promise<void>; // as it is by itself, and says so when that does not work
}

// usePlacing puts directives where they belong in a text. The server knows where that is, and the editor does it.
export function usePlacing(written: () => Written, editor: Editor): Placing {
  // Somebody may write on while the server thinks about it. Then it may belong elsewhere, and is asked about again.
  async function put(directive: string, values?: Values): Promise<void> {
    for (;;) {
      const { format, body } = written();
      const edit = await placeDirective(format, body, directive, values);
      if (written().body === body && written().format === format) return editor.put(edit);
    }
  }

  const toasts = useToastsStore();
  const { run, error } = useAction((directive: string) => put(directive));

  return {
    text: () => written().body,
    where: async (directive, signal) => {
      const { format, body } = written();
      return (await placeDirective(format, body, directive, undefined, signal)).found;
    },
    show: editor.show,
    put,
    add: async (directive) => {
      if (!(await run(directive)) && error.value) toasts.failed("It is not in the file.", error.value);
    },
  };
}
