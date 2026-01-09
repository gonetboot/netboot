// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent, h, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";

import App from "@/App.vue";
import { usePageTitle } from "@/composables/usePageTitle";
import { routes } from "@/router/routes";

describe("the tab", () => {
  it("is named after its page: by the route, or by the page once it knows", async () => {
    const name = ref("web-01");
    const Named = defineComponent({
      setup() {
        usePageTitle(name);
        return () => h("p");
      },
    });
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: "/named", component: Named, meta: { title: "Machine" } }, ...routes],
    });
    const { default: NotFound } = await import("@/views/NotFoundView.vue");
    await router.push("/named");
    const app = mount(App, { global: { plugins: [router] } });
    await flushPromises();
    expect(document.title).toBe("web-01 · Netboot");
    name.value = "web-02";
    await flushPromises();
    expect(document.title).toBe("web-02 · Netboot");

    await router.push("/no/such/page");
    await flushPromises();
    expect(document.title).toBe("Nothing here · Netboot");
    expect(app.findComponent(NotFound).get("h1").text()).toBe("There is nothing here");

    await router.push("/");
    await flushPromises();
    expect(document.title).toBe("Overview · Netboot");
  });
});
