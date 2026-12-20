<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { DeleteOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { useI18n } from 'vue-i18n'
import { redeemAPI } from '@/api/admin/redeem'
import { useAppStore } from '@/stores/app'
import type { RedeemCodeType } from '@/types'
import CodeDrawer from './CodeDrawer.vue'
import { errorMessage } from './codePresentation'

const props = defineProps<{ open: boolean; type?: RedeemCodeType; search?: string }>()
const emit = defineEmits<{ close: []; closed: []; removed: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const ids = shallowRef<number[]>()
const loading = ref(true)
const busy = ref(false)
const problem = ref('')
const hasScope = computed(() => Boolean(props.type || props.search))
const pageSize = 1000
let current: AbortController | undefined

async function prepare() {
  current?.abort()
  const request = new AbortController()
  current = request
  ids.value = undefined
  problem.value = ''
  loading.value = true
  const scope = { status: 'unused' as const, type: props.type, search: props.search, sort_by: 'id', sort_order: 'desc' as const }
  try {
    const first = await redeemAPI.list(1, pageSize, scope, { signal: request.signal })
    if (request.signal.aborted) return
    const snapshot = new Set(first.items.map(code => code.id))
    const newest = first.items[0]?.id
    for (let page = 2; page <= first.pages && newest !== undefined; page++) {
      const result = await redeemAPI.list(page, pageSize, scope, { signal: request.signal })
      if (request.signal.aborted) return
      for (const code of result.items) if (code.id <= newest) snapshot.add(code.id)
    }
    ids.value = [...snapshot]
  } catch {
    if (!request.signal.aborted) problem.value = t('admin.redeem.failedToLoad')
  } finally {
    if (current === request) {
      current = undefined
      loading.value = false
    }
  }
}

async function remove() {
  const snapshot = ids.value
  if (!snapshot?.length || busy.value) return
  let removed = 0
  busy.value = true
  problem.value = ''
  try {
    // 分批提交已确认的 ID；预览后生成的兑换码不加入本次清理。
    for (let start = 0; start < snapshot.length; start += pageSize) {
      const { deleted } = await redeemAPI.batchDelete(snapshot.slice(start, start + pageSize))
      removed += deleted
    }
    if (removed === snapshot.length) appStore.showSuccess(t('admin.redeem.codesDeleted', { count: removed }))
    else appStore.showInfo(t('admin.codes.cleanupPartial', { deleted: removed, total: snapshot.length }))
    emit('removed')
  } catch (error) {
    await prepare()
    problem.value = [removed ? t('admin.redeem.codesDeleted', { count: removed }) : '', errorMessage(error, t('admin.redeem.failedToDeleteUnused'))]
      .filter(Boolean).join(' · ')
  } finally {
    busy.value = false
  }
}

onMounted(prepare)
onUnmounted(() => current?.abort())
</script>

<template>
  <CodeDrawer :open="open" :title="t('admin.codes.cleanup')" :busy="busy" @close="emit('close')" @closed="emit('closed')">
    <div class="code-panel-flow">
      <div class="code-detail">
        <span>{{ t(hasScope ? 'admin.codes.cleanupFiltered' : 'admin.codes.cleanupAll') }}</span>
        <div v-if="hasScope" class="code-tag-row">
          <AntTag v-if="type">{{ t('admin.redeem.types.' + type) }}</AntTag>
          <AntTag v-if="search">{{ search }}</AntTag>
        </div>
      </div>
      <AntAlert v-if="problem" type="warning" show-icon :message="problem">
        <template v-if="!ids" #action><AntButton type="link" size="small" @click="prepare">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <div v-if="loading" class="code-spinner"><AntSpin /></div>
      <AntAlert v-else-if="ids?.length" type="warning" show-icon :message="t('admin.codes.cleanupConfirm', { count: ids.length })" />
      <AntEmpty v-else-if="ids" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.redeem.noUnusedCodes')" />
    </div>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" danger :disabled="!ids?.length" :loading="busy" @click="remove">
        <template #icon><DeleteOutlined aria-hidden="true" /></template>
        {{ ids?.length ? t('admin.codes.deleteCount', { count: ids.length }) : t('common.delete') }}
      </AntButton>
    </template>
  </CodeDrawer>
</template>
