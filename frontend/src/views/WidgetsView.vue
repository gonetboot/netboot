<script setup lang="ts">
import { onMounted, ref } from "vue";

import { errorMessage } from "@/api/client";
import { createWidget, deleteWidget, listWidgets } from "@/api/widgets";
import type { Widget } from "@/types/api";

const widgets = ref<Widget[]>([]);
const total = ref(0);
const name = ref("");
const error = ref("");

async function load(): Promise<void> {
  try {
    const page = await listWidgets({ limit: 50 });
    widgets.value = page.items;
    total.value = page.total;
    error.value = "";
  } catch (e) {
    error.value = errorMessage(e);
  }
}

async function add(): Promise<void> {
  try {
    await createWidget({ name: name.value, description: "" });
    name.value = "";
    await load();
  } catch (e) {
    error.value = errorMessage(e);
  }
}

async function remove(id: number): Promise<void> {
  try {
    await deleteWidget(id);
    await load();
  } catch (e) {
    error.value = errorMessage(e);
  }
}

onMounted(load);
</script>

<template>
  <h1 class="h4">Widgets <small class="text-body-secondary">({{ total }})</small></h1>
  <div v-if="error" class="alert alert-danger">{{ error }}</div>

  <form class="input-group mb-3" @submit.prevent="add">
    <input v-model="name" class="form-control" placeholder="New widget name" required maxlength="255" />
    <button class="btn btn-primary" type="submit"><i class="bi bi-plus-lg"></i> Add</button>
  </form>

  <table class="table table-hover">
    <thead>
      <tr><th>Name</th><th>Created</th><th></th></tr>
    </thead>
    <tbody>
      <tr v-for="w in widgets" :key="w.id">
        <td>{{ w.name }}</td>
        <td>{{ new Date(w.created_at).toLocaleString() }}</td>
        <td class="text-end">
          <button class="btn btn-sm btn-outline-danger" @click="remove(w.id)"><i class="bi bi-trash"></i></button>
        </td>
      </tr>
    </tbody>
  </table>
</template>
