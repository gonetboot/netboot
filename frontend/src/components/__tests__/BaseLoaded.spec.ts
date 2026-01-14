// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, onMounted } from "vue";

import { ApiError } from "@/api/http";
import BaseLoaded from "@/components/BaseLoaded.vue";
import { useLoad } from "@/composables/useLoad";

function page(read: () => Promise<string[]>): VueWrapper {
  return mount(
    defineComponent({
      components: { BaseLoaded },
      setup() {
        const names = useLoad(read);
        onMounted(names.load);
        return { names };
      },
      template: `
        <BaseLoaded v-slot="{ data }" :of="names" what="the machines"><p class="names">{{ data.join() }}</p></BaseLoaded>
        <button class="reload" @click="names.load()">Reload</button>`,
    }),
  );
}

describe("what is read from the server", () => {
  it("has its shape there until it is, and says that it is coming", async () => {
    const answer = Promise.withResolvers<string[]>();
    const at = page(() => answer.promise);
    expect(at.get("[role=status]").text()).toBe("Loading the machines");
    expect(at.findAll(".nb-row")).toHaveLength(3);
    answer.resolve(["web-01", "web-02"]);
    await flushPromises();
    expect(at.get(".names").text()).toBe("web-01,web-02");
    expect(at.find("[role=status]").exists()).toBe(false);
  });

  it("says why it could not be read, and is read again at the press of a button", async () => {
    const read = vi.fn<() => Promise<string[]>>();
    read.mockRejectedValueOnce(new ApiError(500, "The database does not answer."));
    read.mockResolvedValueOnce(["web-01"]);
    const at = page(read);
    await flushPromises();
    expect(at.get("[role=alert] p").text()).toBe("The database does not answer.");
    expect(at.find("[role=status]").exists()).toBe(false);
    await at.get("[role=alert] button").trigger("click");
    await flushPromises();
    expect(at.find("[role=alert]").exists()).toBe(false);
    expect(at.get(".names").text()).toBe("web-01");
  });

  it("stays when it cannot be read once more", async () => {
    const read = vi.fn<() => Promise<string[]>>().mockResolvedValueOnce(["web-01"]);
    read.mockRejectedValueOnce(new ApiError(500, "The database does not answer."));
    const at = page(read);
    await flushPromises();
    await at.get(".reload").trigger("click");
    await flushPromises();
    expect(at.get("[role=alert] p").text()).toBe("The database does not answer.");
    expect(at.get(".names").text()).toBe("web-01");
  });
});
