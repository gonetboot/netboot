<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseLabelled from "@/components/BaseLabelled.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import CardChoice, { type Card } from "@/components/CardChoice.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { changeHttps, type Https, type HttpsChanges } from "@/features/server-settings/api";
import { isHere } from "@/features/server-settings/https";

// How these pages come over HTTPS: with a certificate of the server's own or one that somebody brings, and at which port.
const props = defineProps<{ https: Https }>();
const emit = defineEmits<{ close: []; saved: [https: Https] }>();

const on = props.https.settings.https_enabled === "true";
const there = props.https.certificate;
type From = "made" | "brought";
const was: From = there?.issuer ? "brought" : "made";
const from = ref<From>(was);
const FROM: Card<From>[] = [
  { value: "made", name: "Netboot makes it", says: "Browsers ask once whether to trust it" },
  { value: "brought", name: "Bring your own", says: "From an authority that your browsers know" },
];

const anew = ref(false);
const certificate = ref("");
const key = ref("");
// What is in some files goes to where it belongs. One can have both in it.
async function read(event: Event): Promise<void> {
  for (const file of (event.target as HTMLInputElement).files ?? []) {
    const text = await file.text();
    if (text.includes("CERTIFICATE-----"))
      certificate.value = [certificate.value.trim(), text].filter(Boolean).join("\n");
    else key.value = text;
  }
}

const said = props.https.settings.https_addr;
const port = ref(said.replace(/^:/, ""));
const redirect = ref(props.https.settings.https_redirect === "true");
const here = isHere(props.https);

const changes = computed((): HttpsChanges => {
  const all: HttpsChanges = { https_enabled: "true" };
  if (port.value.trim() !== said.replace(/^:/, "")) all.https_addr = port.value;
  if (here) all.https_redirect = redirect.value ? "true" : "false";
  if (from.value === "brought") {
    if (certificate.value.trim()) all.https_certificate = certificate.value;
    if (key.value.trim()) all.https_private_key = key.value;
  } else if (there && (was === "brought" || anew.value)) all.https_certificate = "";
  return all;
});
// Without a certificate the server would make one, which is not what was chosen then.
const missing = computed(() => from.value === "brought" && was === "made" && !certificate.value.trim());

const { run, busy, error, fields } = useAction(async () => {
  emit("saved", await changeHttps(changes.value));
  emit("close");
});
</script>

<template>
  <MakeWindow
    :title="on ? 'Change HTTPS' : 'Turn HTTPS on'"
    name="HTTPS"
    :says="`At port ${port.trim() || 443}`"
    :act="on ? 'Save' : 'Turn it on'"
    :off="missing"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="lock" colour="slate" size="xl" /></template>
    <CardChoice v-model="from" label="Its certificate" :cards="FROM" />
    <BaseSwitch
      v-if="from === 'made' && there && was === 'made'"
      v-model="anew"
      label="Make another one"
      about="For the names and addresses that this server has by now. Browsers ask about it again."
    />
    <template v-if="from === 'brought'">
      <BaseLabelled
        v-slot="{ id, line }"
        label="Files"
        help="PEM: the certificate with its chain, and its private key. Or paste them below."
      >
        <input
          :id="id"
          type="file"
          class="form-control"
          multiple
          accept=".pem,.crt,.cer,.key,.txt"
          :aria-describedby="line"
          @change="read"
        />
      </BaseLabelled>
      <AreaField
        v-model="certificate"
        label="Certificate"
        mono
        lines
        rows="4"
        autocomplete="off"
        placeholder="-----BEGIN CERTIFICATE-----"
        :help="was === 'brought' ? 'Empty: the one that there is stays.' : undefined"
        :wrong="fields.https_certificate"
      />
      <AreaField
        v-model="key"
        label="Private key"
        mono
        lines
        rows="4"
        autocomplete="off"
        placeholder="-----BEGIN PRIVATE KEY-----"
        help="It is kept encrypted, and nobody is shown it again."
        :wrong="fields.https_private_key"
      />
    </template>
    <BaseField
      v-model="port"
      label="Port"
      mono
      placeholder="443"
      help="Empty: 443, where browsers go by themselves. Machines and scripts go on over plain HTTP where they do now."
      :wrong="fields.https_addr"
    />
    <BaseSwitch
      v-if="here"
      v-model="redirect"
      label="Send browsers here"
      about="Whoever opens a page over plain HTTP. No machine is, and no script."
    />
    <p v-if="fields.https_redirect" class="invalid-feedback d-block" role="alert">{{ fields.https_redirect }}</p>
  </MakeWindow>
</template>
