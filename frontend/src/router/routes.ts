// SPDX-License-Identifier: Apache-2.0

import type { RouteRecordRaw } from "vue-router";

declare module "vue-router" {
  interface RouteMeta {
    title?: string; // of the tab. A page that has to load something first calls usePageTitle.
    part?: string; // the part of the menu that it belongs to, where it is not that part's first page
  }
}

// Every page, fetched when it is first gone to.
export const routes: RouteRecordRaw[] = [
  {
    path: "/",
    name: "overview",
    component: () => import("@/features/overview/OverviewView.vue"),
    meta: { title: "Overview" },
  },
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "Nothing here" },
  },
];
