<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, shallowRef } from "vue";

import type { DhcpMode } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import BaseTile from "@/components/BaseTile.vue";
import DraftForm from "@/components/DraftForm.vue";
import NotRunning from "@/components/NotRunning.vue";
import PictureChoice, { type Choice } from "@/components/PictureChoice.vue";
import { useDraft } from "@/composables/useDraft";
import { changeNetworkBoot, type NetworkBoot } from "@/features/network-boot/api";
import ListenFields from "@/features/network-boot/components/ListenFields.vue";
import StartAnswering from "@/features/network-boot/components/StartAnswering.vue";
import WiresPicture from "@/features/network-boot/components/WiresPicture.vue";
import { howItRuns } from "@/features/network-boot/words";
import { notRunning } from "@/utils/running";

const props = defineProps<{ boot: NetworkBoot }>();
const emit = defineEmits<{ changed: [] }>();

const failed = computed(() => notRunning(props.boot));

const form = useDraft(
  () => props.boot.settings,
  async (changes) => {
    const now = await changeNetworkBoot(changes);
    emit("changed");
    // What does not run is said at the top, which is out of sight for whoever has changed a port at the foot of the page.
    if (notRunning(now).length) window.scrollTo({ top: 0 });
    return now.settings;
  },
);
const { draft, fields } = form;

const tftp = computed({
  get: () => draft.value.tftp_enabled === "true",
  set: (on) => (draft.value.tftp_enabled = on ? "true" : "false"),
});

// Each reaches more machines than the one before it.
const MODES: Choice<DhcpMode>[] = [
  { value: "off", name: "Off", says: "Your DHCP server sends machines here itself, with next-server and a boot file." },
  {
    value: "proxy",
    name: "Beside your DHCP server",
    says: "It goes on giving out the addresses, and this answers only machines asking to boot.",
  },
  {
    value: "server",
    name: "Give out addresses too",
    says: "For a network with no DHCP server. A machine gets its own address, or one from its network’s range.",
  },
];
const reach = (mode: DhcpMode): number => MODES.findIndex(({ value }) => value === mode);

const asked = shallowRef<{ mode: Exclude<DhcpMode, "off">; answer: (starts: boolean) => void } | null>(null);
function askFirst(): Promise<boolean> {
  const mode = draft.value.dhcp_mode;
  if (mode === "off" || reach(mode) <= reach(props.boot.settings.dhcp_mode)) return Promise.resolve(true);
  return new Promise((answer) => (asked.value = { mode, answer }));
}
function answer(starts: boolean): void {
  asked.value?.answer(starts);
  asked.value = null;
}
</script>

<template>
  <NotRunning v-if="failed.length" :failed="failed" @changed="emit('changed')" />
  <DraftForm :of="form" what="the settings" :first="askFirst">
    <div class="grid">
      <BaseTile class="g-col-12" title="Who tells a machine where to boot" :note="howItRuns(boot.dhcp)">
        <div class="nb-form">
          <PictureChoice
            v-slot="{ choice }"
            v-model="draft.dhcp_mode"
            label="How DHCP is answered"
            bare
            :choices="MODES"
            large
            :fixed="boot.fixed.dhcp_mode"
            :wrong="fields.dhcp_mode"
          >
            <WiresPicture :mode="choice.value" />
          </PictureChoice>
          <BaseNote v-if="draft.dhcp_mode === 'server' && !boot.gives_out" tone="warning">
            No network has a range to give out yet, so only a machine with an address of its own is given one.
            <template #end>
              <RouterLink class="btn btn-sm btn-tile" :to="{ name: 'networks' }">See the networks</RouterLink>
            </template>
          </BaseNote>
        </div>
      </BaseTile>
      <BaseTile class="g-col-12 g-col-lg-7 align-self-start" title="This server">
        <div class="nb-form">
          <BaseSwitch
            v-model="tftp"
            label="Answer TFTP"
            about="How a machine’s firmware fetches its first bootloader. A network that hands out iPXE some other way does not need it."
            :fixed="boot.fixed.tftp_enabled"
          />
          <BaseField
            v-model="draft.dhcp_server_ip"
            label="Its address"
            mono
            :placeholder="boot.address"
            help="What machines are told to come back to. Empty: the one its default route leaves from."
            :fixed="boot.fixed.dhcp_server_ip"
            :wrong="fields.dhcp_server_ip"
          />
        </div>
      </BaseTile>
      <BaseTile class="g-col-12 g-col-lg-5 align-self-start" title="Who may boot">
        <BaseField
          v-model="draft.media_allowed_cidrs"
          label="Addresses allowed to fetch boot files"
          mono
          help="Empty: anybody who can reach this server. A machine that is booting has no account to sign in with."
          :fixed="boot.fixed.media_allowed_cidrs"
          :wrong="fields.media_allowed_cidrs"
        />
      </BaseTile>
      <ListenFields v-model="draft" class="g-col-12" :boot="boot" :wrong="fields" />
    </div>
    <template #picture><BasePicture icon="hdd-network" colour="orange" size="lg" /></template>
  </DraftForm>
  <StartAnswering v-if="asked" :mode="asked.mode" @act="answer(true)" @close="answer(false)" />
</template>
