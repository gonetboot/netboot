<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import { isWritten, missingOf, type EntryDraft } from "@/features/entries/draft";
import { listed } from "@/utils/words";

// What an entry loads, which is up to how it boots. What was written for another way stays, while somebody makes up their
// mind. A new entry is only asked for what it cannot do without. On its page there is the rest too (all), and each field
// says what is still missing, unless something is wrong elsewhere: that comes first.
const props = defineProps<{ all?: boolean; wrong: Readonly<Record<string, string>> }>();
const draft = defineModel<EntryDraft>({ required: true });

const says = computed(() => props.all && !Object.keys(props.wrong).length);
const needs = (location: string): string =>
  says.value && !location.trim() ? "It needs one: a path on this server, or a whole address." : "";
const files = computed(() => {
  const missing = missingOf(draft.value.files);
  return says.value && missing.length ? `It still needs ${listed(missing)}.` : "";
});

const WHERE = "A path on this server, or a whole address.";
</script>

<template>
  <template v-if="draft.method === 'linux'">
    <BaseField
      v-model="draft.kernel"
      label="Kernel"
      mono
      placeholder="/media/rescue/vmlinuz"
      :help="WHERE"
      :wrong="wrong.kernel || needs(draft.kernel)"
    />
    <BaseField
      v-model="draft.initrds"
      label="Initrd"
      mono
      placeholder="/media/rescue/initrd.img"
      help="More than one is fine, with a space between them. They load in that order."
      :wrong="wrong.initrds"
    />
    <BaseField
      v-if="all"
      v-model="draft.shim"
      label="Shim"
      mono
      placeholder="/media/rescue/shim.efi"
      help="It vouches for the kernel where Secure Boot is on. Without one, a machine needs Secure Boot off."
      :wrong="wrong.shim"
    />
    <AreaField
      v-if="all"
      v-model="draft.cmdline"
      label="Kernel command line"
      mono
      help="What is in {{ }} is filled in for each machine."
      :wrong="wrong.cmdline"
    />
  </template>
  <template v-else-if="draft.method === 'wimboot'">
    <NamesAndValues
      v-model="draft.files"
      label="Files"
      adds="Add a file"
      long
      :help="WHERE"
      :wrong="wrong.files || files"
    />
    <BaseField
      v-if="all"
      v-model="draft.wimboot_args"
      label="Extra wimboot arguments"
      mono
      placeholder="pause gui"
      :wrong="wrong.wimboot_args"
    />
  </template>
  <BaseField
    v-else-if="draft.method === 'iso'"
    v-model="draft.image"
    label="Where the image is"
    mono
    :help="all ? `${WHERE} The machine needs more memory than the image is large.` : WHERE"
    :wrong="wrong.image || needs(draft.image)"
  />
  <AreaField
    v-else
    v-model="draft.script"
    label="Script"
    mono
    rows="9"
    help="It has to begin with #!ipxe. What is in {{ }} is filled in for each machine."
    :wrong="wrong.script || (says && !isWritten(draft.script) ? 'It needs one, which begins with #!ipxe.' : '')"
  />
</template>
