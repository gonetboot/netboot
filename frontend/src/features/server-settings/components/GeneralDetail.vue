<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import CardChoice, { type Card } from "@/components/CardChoice.vue";
import DraftForm from "@/components/DraftForm.vue";
import { useDraft } from "@/composables/useDraft";
import { changeGeneral, type General, type Level } from "@/features/server-settings/api";
import DiskTile from "@/features/server-settings/components/DiskTile.vue";
import DropMetricsToken from "@/features/server-settings/components/DropMetricsToken.vue";
import MakeMetricsToken from "@/features/server-settings/components/MakeMetricsToken.vue";
import MetricsTile from "@/features/server-settings/components/MetricsTile.vue";
import RunningOn from "@/features/server-settings/components/RunningOn.vue";

const props = defineProps<{ general: General }>();
const emit = defineEmits<{ changed: [] }>();

const form = useDraft(
  () => props.general.settings,
  async (changes) => {
    const { settings } = await changeGeneral(changes);
    emit("changed");
    return settings;
  },
);
const { draft, fields } = form;

const LEVELS: Card<Level>[] = [
  { value: "debug", name: "Everything", says: "For finding a fault" },
  { value: "info", name: "What it does", says: "As it comes" },
  { value: "warn", name: "Warnings", says: "And errors" },
  { value: "error", name: "Errors", says: "Only" },
];

// A proxy nobody has listed is pointed out until it is in the field.
const proxies = useTemplateRef("proxies");
const proxy = computed(() => {
  const listed = draft.value.trusted_proxies.split(/[\s,]+/);
  return props.general.proxy && !listed.includes(props.general.proxy.address) ? props.general.proxy : null;
});
function trust(address: string): void {
  draft.value.trusted_proxies = [draft.value.trusted_proxies.trim(), address].filter(Boolean).join(", ");
  proxies.value?.focus();
}

const asked = ref<"make" | "drop" | null>(null);
</script>

<template>
  <DiskTile v-if="general.disk" :disk="general.disk" />
  <DraftForm :of="form" what="the settings">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <BaseTile title="How it is reached">
          <div class="nb-form">
            <BaseField
              v-model="draft.public_url"
              label="Address machines are told"
              mono
              placeholder="http://10.20.0.5:8080"
              help="Empty: the address a machine reached this server on. Set it behind a proxy, or for a server on several networks. Machines with a BIOS need http://."
              :fixed="general.fixed.public_url"
              :wrong="fields.public_url"
            />
            <BaseField
              ref="proxies"
              v-model="draft.trusted_proxies"
              label="Proxies in front of it"
              mono
              placeholder="None"
              help="Empty trusts none. Sign-in, and who may boot, go by who a listed proxy says a request is for."
              :fixed="general.fixed.trusted_proxies"
              :wrong="fields.trusted_proxies"
            />
            <BaseNote v-if="proxy" tone="warning">
              This page came through <b>{{ proxy.address }}</b>, which says it is for <b>{{ proxy.for }}</b>. If that is
              your proxy,
              <template v-if="general.fixed.trusted_proxies"
                >name it in <code>{{ general.fixed.trusted_proxies }}</code>.</template
              >
              <template v-else>trust it.</template>
              <template v-if="!general.fixed.trusted_proxies" #end>
                <button type="button" class="btn btn-sm btn-tile" @click="trust(proxy.address)">
                  Trust {{ proxy.address }}
                </button>
              </template>
            </BaseNote>
          </div>
        </BaseTile>
        <BaseTile title="What it writes down">
          <CardChoice
            v-model="draft.log_level"
            label="How much it logs"
            :cards="LEVELS"
            short
            :fixed="general.fixed.log_level"
            :wrong="fields.log_level"
          >
            <template #help>
              What it has said is under <RouterLink class="nb-link" :to="{ name: 'settings-logs' }">Logs</RouterLink>.
            </template>
          </CardChoice>
        </BaseTile>
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <RunningOn :server="general.server" />
        <MetricsTile :metrics="general.metrics" @make="asked = 'make'" @drop="asked = 'drop'" />
      </div>
    </div>
    <template #picture><BasePicture icon="sliders" colour="slate" size="lg" /></template>
  </DraftForm>
  <MakeMetricsToken
    v-if="asked === 'make'"
    :another="general.metrics.token"
    @close="asked = null"
    @made="emit('changed')"
  />
  <DropMetricsToken v-else-if="asked === 'drop'" @close="asked = null" @dropped="emit('changed')" />
</template>
