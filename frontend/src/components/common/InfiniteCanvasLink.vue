<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMenuLabels } from '@/composables/useMenuLabels'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { imageStudioUrl } from '@/router/workspace'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const { menuLabel } = useMenuLabels()
const { menuVisible } = useMenuVisibility()
const label = computed(() => menuLabel(imageStudioUrl, t('nav.infiniteCanvas')))
</script>

<template>
  <a v-if="menuVisible(imageStudioUrl)" :href="imageStudioUrl" target="_blank" rel="noopener noreferrer"
    :title="label" class="inline-flex min-w-0 items-center gap-1">
    <span class="truncate">{{ label }}</span>
    <Icon name="externalLink" size="xs" class="shrink-0" aria-hidden="true" />
  </a>
</template>
