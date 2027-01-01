// SPDX-License-Identifier: Apache-2.0

import { START_LOCATION, type NavigationGuard, type RouteLocationNormalized } from "vue-router";

import { ApiError, health } from "@/api/http";
import { APP_NAME } from "@/content/app";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

// Every page has a script of its own, which is fetched when the page is first gone to. Its name comes from what is in it,
// so a tab that was open while Netboot was updated asks for scripts that are gone. The browser gets the new ones by loading
// the address anew.
//
// This is the last of all guards: by then whoever leaves something behind that is not saved has said that they mean to.
export function fetchScript(here: () => RouteLocationNormalized, loadAnew: (address: string) => void): NavigationGuard {
  return async (to, from) => {
    const page = to.matched.at(-1)?.components?.default;
    if (typeof page !== "function") return true; // it is here already
    try {
      await (page as () => Promise<unknown>)();
      return true; // the router asks for it once more, and has it at once
    } catch (error) {
      console.error(`${APP_NAME}: the script of ${to.path} did not come`, error);
    }
    if (useSessionStore().trouble) return false; // App.vue says that in place of any page, and goes here again by itself

    // A tab that has only just been loaded knows the newest names. If that did not help, it never will.
    if (from === START_LOCATION) {
      const why = "Not all of it came from the server. Loading it again may help.";
      useToastsStore().failed("This page did not open.", why);
      return false;
    }

    // A server that is away is waited for on the page that is open, which says so. They may have gone elsewhere meanwhile.
    if (!(await answers()) || here() !== from) return false;
    loadAnew(to.fullPath);
    return new Promise(() => undefined); // the browser is on its way there
  };
}

// answers says whether Netboot is there, well or not.
function answers(): Promise<boolean> {
  return health().then(
    () => true,
    (e: unknown) => e instanceof ApiError && e.status > 0,
  );
}
