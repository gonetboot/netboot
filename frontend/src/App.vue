<script setup lang="ts">
import { RouterLink, RouterView } from "vue-router";
</script>

<template>
  <nav class="navbar navbar-expand border-bottom mb-3">
    <div class="container-fluid">
      <RouterLink class="navbar-brand" to="/">Netboot</RouterLink>
      <ul class="navbar-nav">
        <li class="nav-item">
          <RouterLink class="nav-link" to="/widgets">Widgets</RouterLink>
        </li>
      </ul>
    </div>
  </nav>
  <main class="container-fluid">
    <RouterView />
  </main>
</template>
