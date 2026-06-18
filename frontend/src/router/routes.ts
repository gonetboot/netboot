// SPDX-License-Identifier: Apache-2.0

import type { RouteRecordRaw } from "vue-router";

import type { Role } from "@/content/roles";

declare module "vue-router" {
  interface RouteMeta {
    door?: boolean; // it is there before anybody is signed in, and has no menu
    role?: Role; // it takes this role, or a higher one
    title?: string; // of the tab. A page that has to load something first calls usePageTitle.
    part?: string; // the part of the menu that it belongs to, where it is not that part's first page
  }
}

// Every page, fetched when it is first gone to.
export const routes: RouteRecordRaw[] = [
  {
    path: "/login",
    name: "sign-in",
    component: () => import("@/features/signing-in/SignInView.vue"),
    meta: { title: "Sign in", door: true },
  },
  {
    path: "/setup",
    name: "setup",
    component: () => import("@/features/signing-in/SetupView.vue"),
    meta: { title: "Set up", door: true },
  },
  {
    path: "/first-password",
    name: "first-password",
    component: () => import("@/features/signing-in/FirstPasswordView.vue"),
    meta: { title: "Choose your password", door: true },
  },
  {
    path: "/",
    name: "overview",
    component: () => import("@/features/overview/OverviewView.vue"),
    meta: { title: "Overview" },
  },
  {
    path: "/activity",
    name: "activity",
    component: () => import("@/features/overview/ActivityView.vue"),
    meta: { title: "What happened", part: "overview" },
  },
  {
    path: "/machines",
    name: "machines",
    component: () => import("@/features/machines/MachinesView.vue"),
    meta: { title: "Machines" },
  },
  {
    path: "/machines/:id(\\d+)",
    name: "machine",
    component: () => import("@/features/machines/MachineView.vue"),
    props: true,
    meta: { title: "Machine", part: "machines" },
  },
  {
    path: "/machines/:id(\\d+)/edit",
    name: "machine-edit",
    component: () => import("@/features/machines/MachineEditView.vue"),
    props: true,
    meta: { title: "Edit a machine", part: "machines", role: "operator" },
  },
  {
    path: "/groups",
    name: "groups",
    component: () => import("@/features/groups/GroupsView.vue"),
    meta: { title: "Groups" },
  },
  {
    path: "/groups/:id(\\d+)",
    name: "group",
    component: () => import("@/features/groups/GroupView.vue"),
    props: true,
    meta: { title: "Group", part: "groups" },
  },
  {
    path: "/groups/:id(\\d+)/activity",
    name: "group-activity",
    component: () => import("@/features/groups/GroupActivityView.vue"),
    props: true,
    meta: { title: "What happened", part: "groups" },
  },
  {
    path: "/networks",
    name: "networks",
    component: () => import("@/features/networks/NetworksView.vue"),
    meta: { title: "Networks" },
  },
  {
    path: "/networks/:id(\\d+)",
    name: "network",
    component: () => import("@/features/networks/NetworkView.vue"),
    props: true,
    meta: { title: "Network", part: "networks" },
  },
  {
    path: "/boot-entries",
    name: "boot-entries",
    component: () => import("@/features/entries/EntriesView.vue"),
    meta: { title: "Boot entries" },
  },
  {
    path: "/boot-entries/:id(\\d+)",
    name: "boot-entry",
    component: () => import("@/features/entries/EntryView.vue"),
    props: true,
    meta: { title: "Boot entry", part: "boot-entries" },
  },
  {
    path: "/media",
    name: "media",
    component: () => import("@/features/media/MediaView.vue"),
    meta: { title: "Media" },
  },
  {
    path: "/templates",
    name: "templates",
    component: () => import("@/features/templates/TemplatesView.vue"),
    meta: { title: "Templates" },
  },
  {
    path: "/templates/:id(\\d+)",
    name: "template",
    component: () => import("@/features/templates/TemplateView.vue"),
    props: true,
    meta: { title: "Template", part: "templates" },
  },
  {
    path: "/snippets/:id(\\d+)",
    name: "snippet",
    component: () => import("@/features/templates/SnippetView.vue"),
    props: true,
    meta: { title: "Snippet", part: "templates" },
  },
  {
    path: "/settings",
    name: "settings",
    redirect: { name: "settings-account" }, // their first page
  },
  {
    path: "/settings/account",
    name: "settings-account",
    component: () => import("@/features/your-account/ProfileView.vue"),
    meta: { title: "Profile" },
  },
  {
    path: "/settings/sessions",
    name: "settings-sessions",
    component: () => import("@/features/your-account/SessionsView.vue"),
    meta: { title: "Sessions" },
  },
  {
    path: "/settings/tokens",
    name: "settings-tokens",
    component: () => import("@/features/your-account/TokensView.vue"),
    meta: { title: "API tokens" },
  },
  {
    path: "/settings/general",
    name: "settings-general",
    component: () => import("@/features/server-settings/GeneralView.vue"),
    meta: { title: "General", role: "admin" },
  },
  {
    path: "/settings/network-boot",
    name: "settings-network-boot",
    component: () => import("@/features/network-boot/NetworkBootView.vue"),
    meta: { title: "Network boot", role: "admin" },
  },
  {
    path: "/settings/install",
    name: "settings-install",
    component: () => import("@/features/install-defaults/InstallView.vue"),
    meta: { title: "Install defaults", role: "operator" },
  },
  {
    path: "/settings/logs",
    name: "settings-logs",
    component: () => import("@/features/server-settings/LogsView.vue"),
    meta: { title: "Logs", role: "admin" },
  },
  {
    path: "/settings/users",
    name: "settings-users",
    component: () => import("@/features/users/UsersView.vue"),
    meta: { title: "Users", role: "admin" },
  },
  {
    path: "/settings/users/:id(\\d+)",
    name: "settings-user",
    component: () => import("@/features/users/UserView.vue"),
    props: true,
    meta: { title: "User", role: "admin", part: "settings-users" },
  },
  {
    path: "/settings/sign-in",
    name: "settings-sign-in",
    component: () => import("@/features/ways/WaysView.vue"),
    meta: { title: "Sign-in", role: "admin" },
  },
  {
    path: "/settings/sign-in/:kind(directory|oidc|saml)",
    name: "settings-way",
    component: () => import("@/features/ways/WayView.vue"),
    props: true,
    meta: { title: "Sign-in", role: "admin", part: "settings-sign-in" },
  },
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "Nothing here" },
  },
];
