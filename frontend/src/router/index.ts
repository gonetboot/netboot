// SPDX-License-Identifier: Apache-2.0

import { nextTick } from "vue";
import {
  createRouter,
  createWebHistory,
  START_LOCATION,
  type NavigationGuardWithThis,
  type NavigationHookAfter,
  type Router,
  type RouterHistory,
  type RouterScrollBehavior,
} from "vue-router";

import { requireSignIn } from "@/router/guards";
import { routes } from "@/router/routes";
import { fetchScript } from "@/router/scripts";
import { idAt, samePage } from "@/utils/pages";

// A new page starts at its top, one that is gone back to is where it was left, and a change of the query alone, which is
// a search or a filter, moves nothing.
export const scrollBehavior: RouterScrollBehavior = (to, from, saved) => {
  if (saved) return saved;
  const same = samePage(to, from);
  if (to.hash && !(same && to.hash === from.hash)) return { el: to.hash };
  return same ? false : { top: 0 };
};

// The focus would stay on the link that was pressed, in the menu. It goes to the page, for whoever gets about with a
// keyboard or has it read out, unless the page has put it somewhere itself.
export const focusMain: NavigationHookAfter = async (to, from, failure) => {
  if (failure || from === START_LOCATION || samePage(to, from)) return;
  await nextTick();
  const main = document.getElementById("main");
  if (main && !main.contains(document.activeElement)) main.focus({ preventScroll: true });
};

// noteWhat has an address know what its page is about for as long as that is open. By then a link can have said that the
// address belongs to something else: whatever took the place of a machine often gets its name.
const noteWhat: NavigationGuardWithThis<undefined> = (to, from) => {
  to.meta.id = to.path === from.path ? from.meta.id : idAt(to);
};

// loadAnew has the browser load an address as if somebody had just typed it in. One that it is at already may only be
// scrolled in when it has a # in it, so for that there is another way.
function loadAnew(address: string): void {
  if (new URL(address, location.origin).href === location.href) location.reload();
  else location.assign(address);
}

export function makeRouter(history: RouterHistory, load = loadAnew): Router {
  const beforeEnter = fetchScript(() => router.currentRoute.value, load);
  const router = createRouter({ history, routes: routes.map((route) => ({ ...route, beforeEnter })), scrollBehavior });
  router.beforeEach(noteWhat);
  router.beforeEach(requireSignIn);
  router.afterEach(focusMain);
  return router;
}

export default makeRouter(createWebHistory(import.meta.env.BASE_URL));
