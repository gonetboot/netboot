import { createRouter, createWebHistory } from "vue-router";

/**
 * Every route, lazily loaded except the landing page.
 *
 * History mode rather than hash mode: the Go server answers every unknown
 * non-API path with index.html (api/ui/ui.go), so deep links work on reload.
 */
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/", name: "home", component: () => import("@/views/HomeView.vue") },
    { path: "/widgets", name: "widgets", component: () => import("@/views/WidgetsView.vue") },
    { path: "/:pathMatch(.*)*", name: "not-found", component: () => import("@/views/NotFoundView.vue") },
  ],
});

export default router;
