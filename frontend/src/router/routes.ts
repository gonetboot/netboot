// SPDX-License-Identifier: Apache-2.0

import type { RouteRecordRaw } from "vue-router";

declare module "vue-router" {
  interface RouteMeta {
    title?: string; // of the tab. A page that has to load something first calls usePageTitle.
  }
}

// Every page, fetched when it is first gone to.
export const routes: RouteRecordRaw[] = [
  { path: "/", name: "home", component: () => import("@/views/HomeView.vue") },
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "Nothing here" },
  },
];
