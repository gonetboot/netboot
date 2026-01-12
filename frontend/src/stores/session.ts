// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";

import { ApiError, call, errorMessage, onUnauthorized } from "@/api/http";
import { RANKS, type Role } from "@/content/roles";

// Who is signed in, as far as the page knows. The session itself is a cookie that no script can read, and that the
// browser sends along with every request.

export interface Me {
  id: number;
  username: string;
  full_name: string;
  email: string;
  role: Role;
  source: "local" | "directory" | "oidc" | "saml"; // of the account: who keeps the password
  must_change_password: boolean; // because somebody else chose it
  created_at: string;
}

// Setup is whether the server still has to be given its first account, and whether it can be: only for a while after
// it has started.
export interface Setup {
  needed: boolean;
  open: boolean;
}

export const useSessionStore = defineStore("session", () => {
  const me = ref<Me | null>(null); // nobody
  const setup = ref<Setup>({ needed: false, open: false });
  const trouble = ref(""); // why neither is known, in words
  let known = false;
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
    const door = await call<{ setup: Setup; me: Me | null }>("GET", "/auth");
    setup.value = door.setup;
    me.value = door.me;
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
    me.value = await call<Me>("POST", "/auth/sign-in", { username, password, remember });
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
  }

  // can says whether whoever is signed in may do what takes this role.
  const can = computed(() => (role: Role) => me.value !== null && RANKS.indexOf(me.value.role) >= RANKS.indexOf(role));

  onScopeDispose(onUnauthorized(forget));

  return { me, setup, trouble, know, again, setUp, signIn, changePassword, signOut, can };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useSessionStore, import.meta.hot));
}
