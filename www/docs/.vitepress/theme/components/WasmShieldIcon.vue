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
  <!-- Matches Wox's built-in icons.PluginSandboxed green shield badge. -->
  <svg
    class="wasm-shield-svg"
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 24 24"
    fill="none"
    :width="size"
    :height="size"
    aria-hidden="true"
  >
    <path fill="#22C55E" d="M12 2.25L3.25 5.4v5.35c0 5.05 3.73 9.45 8.75 11 5.02-1.55 8.75-5.95 8.75-11V5.4L12 2.25z" />
    <path stroke="#FFFFFF" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" d="M8.6 12.2l2.3 2.35 4.6-4.8" />
  </svg>
</template>

<style scoped>
.wasm-shield-svg {
  display: block;
  flex-shrink: 0;
}
</style>
