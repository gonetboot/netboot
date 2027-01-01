// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose, ref, shallowRef, watch, type Ref, type ShallowRef } from "vue";

import { errorMessage, NOT_REACHED } from "@/api/http";
import { useConnectionStore } from "@/stores/connection";

const PAUSE_MS = 500;

export interface Answered<T> {
  answer: Readonly<ShallowRef<T | undefined>>; // the last there was
  error: Ref<string>; // why there is no newer one, in words
  ask: () => Promise<void>; // at once
  know: (answer: T) => void; // it is told already, so there is nothing to ask
}

// useWhileWriting asks the server something about what somebody is writing (about): at first, and then whenever they
// pause. There is never more than one question under way, because a new one ends the one before.
export function useWhileWriting<T>(
  about: (() => unknown)[],
  question: (signal: AbortSignal) => Promise<T>,
): Answered<T> {
  const answer = shallowRef<T>();
  const error = ref("");
  let timer = 0;
  let asked: unknown[] = []; // about what, the last time
  let going = new AbortController();

  function stop(): void {
    window.clearTimeout(timer);
    going.abort();
  }
  async function ask(): Promise<void> {
    stop();
    asked = about.map((what) => what());
    const { signal } = (going = new AbortController());
    try {
      const got = await question(signal);
      if (signal.aborted) return;
      answer.value = got;
      error.value = "";
    } catch (e) {
      const why = errorMessage(e);
      if (!signal.aborted && why !== NOT_REACHED) error.value = why; // that one the frame says
    }
  }

  function know(got: T): void {
    stop();
    asked = about.map((what) => what());
    answer.value = got;
    error.value = "";
  }

  watch(about, (now) => {
    window.clearTimeout(timer);
    if (now.some((what, i) => what !== asked[i])) timer = window.setTimeout(() => void ask(), PAUSE_MS);
  });
  const connection = useConnectionStore();
  watch(() => connection.returns, ask);
  onScopeDispose(stop);
  void ask();

  return { answer, error, ask, know };
}
