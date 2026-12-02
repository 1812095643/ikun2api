<script setup lang="ts">
import { onClickOutside, useEventListener } from '@vueuse/core'
import { nextTick, shallowRef, useId, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ items: { id: string; label: string; danger?: boolean }[] }>()
const emit = defineEmits<{ select: [id: string] }>()
const { t } = useI18n()
const menuId = useId()
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const menu = useTemplateRef<HTMLUListElement>('menu')
const anchor = shallowRef<{ top: number; left: number; maxHeight: number }>()

function close(focus = false) {
  if (!anchor.value) return
  anchor.value = undefined
  if (focus) trigger.value?.focus()
}

async function toggle() {
  if (anchor.value) { close(true); return }
  const rect = trigger.value?.getBoundingClientRect()
  if (!rect) return
  const roomBelow = window.innerHeight - rect.bottom
  const roomAbove = rect.top
  const maxHeight = Math.max(0, Math.max(roomBelow, roomAbove) - 12)
  const left = Math.max(8, Math.min(window.innerWidth - 168, rect.right - 160))
  anchor.value = { top: rect.bottom + 4, left, maxHeight }
  await nextTick()
  if (!anchor.value || !menu.value) return
  const height = menu.value.offsetHeight
  if (height + 8 > roomBelow && roomAbove > roomBelow) {
    anchor.value = { top: Math.max(8, rect.top - height - 4), left, maxHeight }
  }
  menu.value.querySelector('button')?.focus({ preventScroll: true })
}

onClickOutside(menu, () => close(), { ignore: [trigger] })
useEventListener(window, 'resize', () => close())
useEventListener(window, 'scroll', event => {
  if (event.target !== menu.value) close()
}, { capture: true, passive: true })

function select(id: string) { close(true); emit('select', id) }
</script>

<template>
  <div v-if="items.length">
    <button ref="trigger" type="button" class="btn btn-secondary btn-sm gap-1 whitespace-nowrap"
      :aria-expanded="!!anchor" :aria-controls="anchor ? menuId : undefined" @click="toggle">
      {{ t('teams.ui.more') }}<Icon name="chevronDown" size="xs" />
    </button>
    <Teleport to="body">
      <ul v-if="anchor" :id="menuId" ref="menu" @keydown.esc.prevent.stop="close(true)"
        class="fixed z-[70] w-40 overflow-y-auto rounded-lg bg-white py-1 shadow-lg ring-1 ring-gray-900/10 dark:bg-dark-800 dark:ring-dark-600"
        :style="{ top: anchor.top + 'px', left: anchor.left + 'px', maxHeight: anchor.maxHeight + 'px' }">
        <li v-for="item in items" :key="item.id">
          <button type="button" class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 focus-visible:outline focus-visible:outline-primary-500 dark:hover:bg-dark-700"
            :class="item.danger ? 'text-red-600 dark:text-red-400' : 'text-gray-700 dark:text-dark-100'" @click="select(item.id)">{{ item.label }}</button>
        </li>
      </ul>
    </Teleport>
  </div>
</template>
