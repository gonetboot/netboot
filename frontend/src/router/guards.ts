// SPDX-License-Identifier: Apache-2.0

import type { NavigationGuard, RouteLocationNormalized, RouteLocationRaw } from "vue-router";

import { useSessionStore } from "@/stores/session";
import { next } from "@/utils/next";

// Every page is for somebody who is signed in, but for the few before that (meta.door). Whoever is not is sent to sign
// in and brought back, a server without accounts is set up first, and whoever was given a password chooses their own.
// None of this keeps anybody out. The server does, and this only spares people a page full of errors.
export const requireSignIn: NavigationGuard = async (to) => {
  const session = useSessionStore();
  let goOn: string;
  try {
    await session.know();
    goOn = next(to.query.next);
  } catch {
    return true; // App.vue says that the server could not be asked, and if this threw there would be no page at all
  }
  const { me, setup } = session;

  if (setup.needed) return to.name === "setup" || { name: "setup" };
  if (!me) return to.name === "sign-in" || signInFirst(to);
  if (me.must_change_password) return to.name === "first-password" || { name: "first-password", query: afterwards(to) };
  if (to.meta.door) return goOn;
  if (to.meta.role && !session.can(to.meta.role)) return notHere(to);
  return true;
};

// signInFirst is the sign-in page, which leads back to where somebody wanted to go.
export function signInFirst(to: RouteLocationNormalized): RouteLocationRaw {
  return { name: "sign-in", query: afterwards(to) };
}

function afterwards(to: RouteLocationNormalized): { next?: string } {
  const goOn = to.meta.door ? next(to.query.next) : to.fullPath;
  return goOn === "/" ? {} : { next: goOn };
}

// notHere is the page that says so, at the address that was asked for.
function notHere(to: RouteLocationNormalized): RouteLocationRaw {
  return { name: "not-found", params: { pathMatch: to.path.slice(1).split("/") }, query: to.query, hash: to.hash };
}
