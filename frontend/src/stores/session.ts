// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";

import { ApiError, call, errorMessage, onUnauthorized } from "@/api/http";
import { RANKS, type Role } from "@/content/roles";
import type { Source } from "@/content/sources";
import { useUnsavedStore } from "@/stores/unsaved";

// Who is signed in, as far as the page knows. The session itself is a cookie that no script can read, and that the
// browser sends along with every request.

export interface Me {
  id: number;
  username: string;
  full_name: string;
  email: string;
  role: Role;
  source: Source;
  must_change_password: boolean; // because somebody else chose it
  created_at: string;
}

// Setup is whether the server still has to be given its first account, and whether it can be: only for a while after
// it has started.
export interface Setup {
  needed: boolean;
  open: boolean;
}

// Way is a button for people who have an account at a provider. A directory has none: its people use the ordinary form.
export interface Way {
  kind: Extract<Source, "oidc" | "saml">;
  name: string; // what the button says
}

interface Door {
  setup: Setup;
  ways: Way[];
  refused: { message: string } | null; // why somebody is back from their provider and not signed in, which is said once
  me: Me | null;
}

export const useSessionStore = defineStore("session", () => {
  const me = ref<Me | null>(null); // nobody
  const setup = ref<Setup>({ needed: false, open: false });
  const ways = ref<Way[]>([]);
  const refused = ref(""); // why, in words
  const trouble = ref(""); // why neither is known, in words
  const ended = ref(false); // the session is over, and they are still wanted on the page that they were on
  let known = false;
  let waysAreOld = false; // somebody was signed in since they were read, who may have changed them
  let asking: Promise<void> | null = null;

  // know asks the server both, the first time, and has them in memory from then on. Several who ask at once share one
  // question. It throws when the server cannot say.
  function know(): Promise<void> {
    if (known) return Promise.resolve();
    asking ??= ask()
      .then(
        () => {
          known = true;
          trouble.value = "";
        },
        (e: unknown) => {
          trouble.value = errorMessage(e);
          throw e;
        },
      )
      .finally(() => (asking = null));
    return asking;
  }

  async function ask(): Promise<void> {
    const door = await call<Door>("GET", "/auth");
    setup.value = door.setup;
    ways.value = door.ways;
    refused.value = door.refused?.message ?? "";
    me.value = door.me;
  }

  // lookAgain is for the sign-in page, which may come after somebody who has changed the ways to sign in. When they cannot
  // be read, those that are known have to do.
  async function lookAgain(): Promise<void> {
    if (!waysAreOld) return;
    waysAreOld = false;
    try {
      ways.value = (await call<Door>("GET", "/auth")).ways;
    } catch {
      waysAreOld = true;
    }
  }

  // again asks once more, for when something about them has changed.
  function again(): Promise<void> {
    known = false;
    return know();
  }

  async function setUp(username: string, password: string): Promise<void> {
    me.value = await call<Me>("POST", "/auth/setup", { username, password });
    setup.value = { needed: false, open: false };
  }

  async function signIn(username: string, password: string, remember: boolean): Promise<void> {
    refused.value = "";
    me.value = await call<Me>("POST", "/auth/sign-in", { username, password, remember });
    ended.value = false;
  }

  // lookElsewhere is for somebody whose session has ended, and who may have signed in again in another tab. It never
  // throws: it is asked again in a moment.
  async function lookElsewhere(): Promise<void> {
    const door = await call<Door>("GET", "/auth").catch(() => null);
    if (!door?.me) return;
    me.value = door.me;
    ended.value = false;
  }

  // changePassword gives whoever is signed in another password. Everywhere else they are signed out.
  async function changePassword(current: string, password: string): Promise<void> {
    await call<void>("POST", "/auth/password", { current, password });
    if (me.value) me.value = { ...me.value, must_change_password: false };
  }

  // signOut ends the session, unless it has ended by itself. If the server cannot be told, whoever it is stays signed
  // in, and this throws.
  async function signOut(): Promise<void> {
    try {
      await call<void>("POST", "/auth/sign-out");
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 401) throw e;
    }
    forget();
  }

  function forget(): void {
    me.value = null;
    ended.value = false;
    waysAreOld = true;
  }

  // end is for a session that the server knows no more. What is not saved on the page would go with whoever it is of, so
  // then they stay who they are, until somebody signs in again.
  const unsaved = useUnsavedStore();
  function end(): void {
    if (me.value && unsaved.any) ended.value = true;
    else forget();
  }

  // can says whether whoever is signed in may do what takes this role.
  const can = computed(() => (role: Role) => me.value !== null && RANKS.indexOf(me.value.role) >= RANKS.indexOf(role));

  onScopeDispose(onUnauthorized(end));

  return {
    me,
    setup,
    ways,
    refused,
    trouble,
    ended,
    know,
    again,
    lookAgain,
    setUp,
    signIn,
    lookElsewhere,
    changePassword,
    signOut,
    can,
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useSessionStore, import.meta.hot));
}
