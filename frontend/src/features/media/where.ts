// SPDX-License-Identifier: Apache-2.0

import { ref, type Ref } from "vue";

import { useAction, type Action } from "@/composables/useAction";
import type { From, Source, System } from "@/features/media/api";
import { here } from "@/features/media/words";
import { useToastsStore } from "@/stores/toasts";
import { useUploadsStore } from "@/stores/uploads";

// Where a system is to come from, as somebody says it in a window. Which of it counts is up to the source.
export interface Where {
  source: Source;
  file: File | null; // on this computer
  address: string;
  image: string; // on the server
}

export const complete = ({ source, file, address, image }: Where): boolean =>
  ({ mirror: true, upload: !!file, address: !!address.trim(), server: !!image })[source];

function fromOf({ source, file, address, image }: Where): From {
  switch (source) {
    case "mirror":
      return { source };
    case "upload":
      return { source, from: file?.name, bytes: file?.size };
    case "address":
      return { source, from: address.trim() };
    case "server":
      return { source, from: image };
  }
}

// useGetting is what a window does in the end. The server fetches by itself, so then the window can close. An image on this
// computer is sent, and for as long as that goes on the window shows it (sending).
export function useGetting(
  where: Ref<Where>,
  ask: (from: From) => Promise<System>,
  { changed, close }: { changed: () => void; close: () => void },
): Action<[]> & { sending: Ref<System | null> } {
  const uploads = useUploadsStore();
  const toasts = useToastsStore();
  const sending = ref<System | null>(null);

  const action = useAction(async () => {
    const { source, file } = where.value;
    const system = await ask(fromOf(where.value));
    changed();
    if (source === "upload" && file) {
      sending.value = system;
      void uploads.send(system.id, file).then(close);
      return;
    }
    toasts.done(...onItsWay(system));
    close();
  });
  return { ...action, sending };
}

// onItsWay is what to say of one that the server fetches by itself.
export const onItsWay = (system: System): [words: string, more: string] => [
  `${system.name} is on its way.`,
  here(system)
    ? "Machines go on booting the one that is here until it is done."
    : "It goes on when you leave this page.",
];
