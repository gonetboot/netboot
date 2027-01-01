// SPDX-License-Identifier: Apache-2.0

import { createPinia } from "pinia";
import { createApp } from "vue";

import "@/styles/app.scss";

import App from "@/App.vue";
import { focusPressed } from "@/plugins/focusPressed";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import router from "@/router";
import { useThemeStore } from "@/stores/theme";

const app = createApp(App).use(createPinia());

useThemeStore().init();

app.use(router).use(unexpectedErrors).use(focusPressed).mount("#app");
