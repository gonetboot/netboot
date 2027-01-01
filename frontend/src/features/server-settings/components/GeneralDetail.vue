<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import BaseTile from "@/components/BaseTile.vue";
import CardChoice, { type Card } from "@/components/CardChoice.vue";
import DraftForm from "@/components/DraftForm.vue";
import NotRunning from "@/components/NotRunning.vue";
import { useDraft } from "@/composables/useDraft";
import { changeGeneral, type General, type Https, type Level } from "@/features/server-settings/api";
import DiskTile from "@/features/server-settings/components/DiskTile.vue";
import DropMetricsToken from "@/features/server-settings/components/DropMetricsToken.vue";
import HttpsOff from "@/features/server-settings/components/HttpsOff.vue";
import HttpsTile from "@/features/server-settings/components/HttpsTile.vue";
import HttpsWindow from "@/features/server-settings/components/HttpsWindow.vue";
import MakeMetricsToken from "@/features/server-settings/components/MakeMetricsToken.vue";
import MetricsTile from "@/features/server-settings/components/MetricsTile.vue";
import RunningOn from "@/features/server-settings/components/RunningOn.vue";
import { goesOnAt, plainAt } from "@/features/server-settings/https";
import { listensAt } from "@/utils/addresses";
import { leave } from "@/utils/leave";
import { notRunning } from "@/utils/running";

const props = defineProps<{ general: General; https: Https }>();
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

const requests = computed({
  get: () => draft.value.log_requests === "true",
  set: (on) => (draft.value.log_requests = on ? "true" : "false"),
});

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

const asked = ref<"make" | "drop" | "https" | "https-off" | null>(null);

const failed = computed(() => notRunning({ https: props.https }));
const plain = computed(() => plainAt(listensAt(props.general.server.address).port));
function secured(now: Https): void {
  const at = goesOnAt(props.https, now, plain.value);
  if (at) leave(`${at}/settings/general`);
  else emit("changed");
}
</script>

<template>
  <NotRunning v-if="failed.length" :failed="failed" @changed="emit('changed')" />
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
              :wrong="fields.public_url"
            >
              <template #help>
                Empty: the address a machine reached this server on. Set it behind a proxy, or for a server on several
                networks. Where a proxy has HTTPS, give machines
                <RouterLink class="nb-link" :to="{ name: 'settings-network-boot' }">a port of their own</RouterLink>.
              </template>
            </BaseField>
            <BaseField
              ref="proxies"
              v-model="draft.trusted_proxies"
              label="Proxies in front of it"
              mono
              placeholder="None"
              help="Empty trusts none. Sign-in, and who may boot, go by who a listed proxy says a request is for."
              :wrong="fields.trusted_proxies"
            />
            <BaseNote v-if="proxy" tone="warning">
              This page came through <b>{{ proxy.address }}</b>, which says it is for <b>{{ proxy.for }}</b>. If that is
              your proxy, trust it.
              <template #end>
                <button type="button" class="btn btn-sm btn-tile" @click="trust(proxy.address)">
                  Trust {{ proxy.address }}
                </button>
              </template>
            </BaseNote>
          </div>
        </BaseTile>
        <BaseTile title="What it writes down">
          <div class="nb-form">
            <CardChoice
              v-model="draft.log_level"
              label="How much it logs"
              :cards="LEVELS"
              short
              :wrong="fields.log_level"
            >
              <template #help>
                Machines that boot are always in it. What it has said is under
                <RouterLink class="nb-link" :to="{ name: 'settings-logs' }">Logs</RouterLink>.
              </template>
            </CardChoice>
            <BaseSwitch
              v-model="requests"
              label="Log web requests"
              about="A line for each page and each call of the API. One that is refused is a warning, and one that fails an error."
            />
          </div>
        </BaseTile>
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <HttpsTile :https="https" @change="asked = 'https'" @off="asked = 'https-off'" />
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
  <HttpsWindow v-else-if="asked === 'https'" :https="https" @close="asked = null" @saved="secured" />
  <HttpsOff v-else-if="asked === 'https-off'" :https="https" :plain="plain" @close="asked = null" @saved="secured" />
</template>
