import { createApp } from "vue";

import "@/styles/app.scss";
// Bootstrap's JavaScript is imported wholesale so that data-bs-* attributes
// work without every dropdown and collapse being wrapped in a component. Only
// the pieces that need programmatic control get a wrapper.
import "bootstrap";

import App from "@/App.vue";
import router from "@/router";
import { initColorMode } from "@/theme";

initColorMode();

createApp(App).use(router).mount("#app");
