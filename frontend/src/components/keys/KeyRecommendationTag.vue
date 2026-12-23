<script setup lang="ts">
import { computed } from 'vue'
import type { KeyGroupRecommendation } from '@/api/groups'

const props = defineProps<{
  tag: KeyGroupRecommendation
  active: boolean
  disabled?: boolean
}>()
const accent = computed(() => /^#[0-9a-f]{6}$/i.test(props.tag.color) ? props.tag.color : 'var(--ikun-accent)')
</script>

<template>
  <button type="button" class="key-tag" :aria-pressed="active" :disabled="disabled"
    :style="{ '--tag-accent': accent }" :title="tag.description || tag.label">
    <i aria-hidden="true"></i><span>{{ tag.label }}</span>
  </button>
</template>

<style scoped>
.key-tag { display: inline-flex; align-items: center; justify-content: center; flex: none; gap: 7px; padding: 5px 11px; max-width: 100%; min-height: 32px; border-radius: 6px; border: 1px solid color-mix(in srgb, var(--tag-accent) 30%, var(--ikun-line)); background: color-mix(in srgb, var(--tag-accent) 4%, var(--ikun-panel)); font-size: 12px; line-height: 1.5; color: var(--ikun-text); transition: background var(--ikun-color-duration), border-color var(--ikun-color-duration); }
.key-tag span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.key-tag i { width: 7px; height: 7px; flex: none; background: var(--tag-accent); border-radius: 50%; box-shadow: 0 0 0 1px var(--ikun-line); }
.key-tag:hover, .key-tag[aria-pressed="true"] { border-color: var(--tag-accent); background: color-mix(in srgb, var(--tag-accent) 11%, var(--ikun-panel)); }
.key-tag:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: -2px; }
@media (max-width: 600px) {
  .key-tag { min-height: 36px; }
}
</style>
