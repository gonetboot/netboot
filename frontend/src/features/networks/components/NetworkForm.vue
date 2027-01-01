<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { NetworkSettings } from "@/api/types";
import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import DraftForm from "@/components/DraftForm.vue";
import { useDraft } from "@/composables/useDraft";
import { changeNetwork, getNetwork, type NetworkInFull } from "@/features/networks/api";
import RangeFields from "@/features/networks/components/RangeFields.vue";
import { draftOf, requestOf } from "@/features/networks/draft";

// What can be changed about a network, saved together.
const props = defineProps<{ network: NetworkInFull }>();
const emit = defineEmits<{ changed: [] }>();

const form = useDraft(
  () => draftOf(props.network),
  async (changes) => {
    const saved: NetworkSettings = await changeNetwork(props.network.id, requestOf(changes));
    emit("changed");
    return draftOf(saved);
  },
  { read: async () => draftOf(await getNetwork(props.network.id)) },
);
const { draft, fields } = form;
defineExpose({ undo: form.undo });
</script>

<template>
  <div>
    <DraftForm :of="form" :what="network.name">
      <div class="nb-stack">
        <BaseTile title="About it">
          <div class="nb-form">
            <BaseField v-model="draft.name" label="Name" autocapitalize="words" :wrong="fields.name" />
            <AreaField v-model="draft.comment" label="Comment" rows="1" :wrong="fields.comment" />
          </div>
        </BaseTile>
        <BaseTile title="What machines are told">
          <div class="nb-form grid">
            <BaseField v-model="draft.subnet" class="g-col-12 g-col-sm-6" label="Addresses" :wrong="fields.subnet" />
            <BaseField v-model="draft.gateway" class="g-col-12 g-col-sm-6" label="Gateway" :wrong="fields.gateway" />
            <BaseField
              v-model="draft.name_servers"
              class="g-col-12"
              label="Name servers"
              :wrong="fields.name_servers"
            />
            <BaseField v-model="draft.domain" class="g-col-6 g-col-sm-7" label="Domain" :wrong="fields.domain" />
            <BaseField
              v-model="draft.mtu"
              class="g-col-6 g-col-sm-5"
              label="MTU"
              inputmode="numeric"
              placeholder="1500"
              :wrong="fields.mtu"
            />
          </div>
          <p class="form-text">A machine that sets one of these for itself keeps its own.</p>
        </BaseTile>
        <BaseTile title="Giving out addresses">
          <RangeFields
            v-model="draft.range"
            about="Only while its own DHCP server is on."
            :subnet="draft.subnet"
            :wrong="fields"
          />
        </BaseTile>
      </div>
      <template #picture><BasePicture icon="diagram-3" colour="teal" size="lg" /></template>
    </DraftForm>
  </div>
</template>
