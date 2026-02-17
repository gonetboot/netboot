<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import SelectField from "@/components/SelectField.vue";
import { withValue, wrongWith, type Values } from "@/utils/values";

// Which disk is installed onto. That is two of the variables: one names the disk, and disk_type says where to look for the
// only one. What has something above it that says so too can leave it to that (above). It is told what is wrong with any of
// the variables, and says it when that is the name.
const props = defineProps<{ above?: string; windows?: boolean; help?: string; wrong?: string }>();
const variables = defineModel<Values>({ required: true });

const NAMED = "named";
const names = computed(() => (props.windows ? "windows_disk" : "disk"));
const options = computed(() => [
  ...(props.above ? [{ value: "", name: props.above }] : []),
  { value: props.above ? "auto" : "", name: "Automatic" },
  ...(props.windows
    ? []
    : [
        { value: "nvme", name: "Its only NVMe disk" },
        { value: "scsi", name: "Its only SCSI or SATA disk" },
        { value: "virtio", name: "Its only VirtIO disk" },
        { value: "xen", name: "Its only Xen disk" },
        { value: "emmc", name: "Its only eMMC" },
      ]),
  { value: NAMED, name: "One I name" },
]);

const naming = ref(false); // and nothing has been written yet
const choice = computed({
  get() {
    if (naming.value || variables.value[names.value]) return NAMED;
    return options.value.find(({ value }) => value === variables.value.disk_type)?.value ?? "";
  },
  set(chosen) {
    naming.value = chosen === NAMED;
    const type = chosen === NAMED ? "" : chosen;
    variables.value = withValue(withValue(variables.value, names.value, ""), "disk_type", type);
  },
});
const name = computed({
  get: () => variables.value[names.value] ?? "",
  set(typed) {
    naming.value = true;
    variables.value = withValue(variables.value, names.value, typed.trim());
  },
});

const HELP =
  "Automatic finds the machine’s only disk, whatever it is. With more than one, the install stops and says which it found.";
</script>

<template>
  <SelectField v-model="choice" label="Disk to install onto" :options="options" :help="help ?? HELP" />
  <BaseField
    v-if="choice === NAMED"
    v-model="name"
    label="Which disk"
    mono
    :placeholder="windows ? '0' : '/dev/disk/by-id/…'"
    :wrong="wrongWith(names, wrong)"
    :help="
      windows
        ? 'Its number, as Windows Setup counts them. The first is 0.'
        : 'A name under /dev/disk/by-id stays the same after a reboot.'
    "
  />
</template>
