<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: number;
  }>(),
  {
    size: 16,
  },
);
</script>

<template>
  <!-- Matches Wox's built-in icons.ThemeDynamic layered badge. -->
  <svg
    class="dynamic-theme-icon"
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 24 24"
    fill="none"
    :width="size"
    :height="size"
    aria-hidden="true"
  >
    <path fill="currentColor" d="M11 2.7a2.2 2.2 0 0 1 2 0l8.5 4.4a1.3 1.3 0 0 1 0 2.3L13 13.8a2.2 2.2 0 0 1-2 0L2.5 9.4a1.3 1.3 0 0 1 0-2.3Z" />
    <path fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" d="m3 15 9 4.7 9-4.7" />
  </svg>
</template>

<style scoped>
.dynamic-theme-icon {
  display: block;
  flex-shrink: 0;
}
</style>
