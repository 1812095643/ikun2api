<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { AdminUser, AdminGroup, GroupPlatform } from '@/types'

import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import { SearchOutlined } from '@ant-design/icons-vue'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import GroupReplaceModal from './GroupReplaceModal.vue'

interface GroupRateConfig {
  groupId: number
  groupName: string
  platform: GroupPlatform
  isExclusive: boolean
  defaultRate: number
  customRate: number | null
  isSelected: boolean
}

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits(['close', 'success','pricing'])
const { t } = useI18n()
const appStore = useAppStore()

const groups = ref<AdminGroup[]>([])
const groupConfigs = ref<GroupRateConfig[]>([])
const originalGroupRates = ref<Record<number, number>>({}) // 记录原始专属倍率，用于检测删除
const loading = ref(false)
const loaded = ref(false)
const submitting = ref(false)
const restrictPublicGroups = ref(false)

// 分离专属分组和公开分组
const search = ref('')
const oldGroup = ref<AdminGroup | null>(null)
const replacing = ref(false)
const canReplace = ref(false)
watch(oldGroup, () => { canReplace.value = false })
const original = ref('')
const snapshot = () => JSON.stringify([restrictPublicGroups.value, groupConfigs.value])
const dirty = computed(() => loaded.value && snapshot() !== original.value)
const sections = computed(() => [true, false].map(exclusive => ({
  exclusive,
  rows: groupConfigs.value.filter(c => c.isExclusive === exclusive && c.groupName.toLowerCase().includes(search.value.trim().toLowerCase()))
})))
let request = 0
const load = async () => {
  const version = ++request
  loaded.value = false
  loading.value = true
  try {
    const res = await adminAPI.groups.list(1, 1000)
    const items = [...res.items]
    for (let page = 2; page <= res.pages; page++) {
      if (request !== version) return
      const more = await adminAPI.groups.list(page, 1000)
      items.push(...more.items)
    }
    if (request !== version) return
    // 只显示标准类型且活跃的分组
    groups.value = items.filter((g) => g.subscription_type === 'standard' && g.status === 'active')

    // 初始化配置
    const userAllowedGroups = props.user?.allowed_groups || []
    const userGroupRates = props.user?.group_rates || {}
    restrictPublicGroups.value = props.user?.restrict_public_groups ?? false

    // 保存原始专属倍率，用于检测删除操作
    originalGroupRates.value = { ...userGroupRates }

    groupConfigs.value = groups.value.map((g) => ({
      groupId: g.id,
      groupName: g.name,
      platform: g.platform,
      isExclusive: g.is_exclusive,
      defaultRate: g.rate_multiplier,
      customRate: userGroupRates[g.id] ?? null,
      // 专属分组：检查是否在 allowed_groups 中
      // 公开分组：未开启限制时恒可用；开启后同样以 allowed_groups 为准
      isSelected:
        g.is_exclusive || restrictPublicGroups.value ? userAllowedGroups.includes(g.id) : true,
    }))
    original.value = snapshot()
    loaded.value = true
  } catch (error) {
    console.error('Failed to load groups:', error)
  } finally {
    if (request === version) loading.value = false
  }
}

const toggleRestrictPublicGroups = () => {
  restrictPublicGroups.value = !restrictPublicGroups.value
  if (!restrictPublicGroups.value) {
    for (const config of groupConfigs.value) {
      if (!config.isExclusive) config.isSelected = true
    }
  }
}

watch([() => props.show, () => props.user?.id], ([open]) => {
  request++
  search.value = ''
  oldGroup.value = null
  groupConfigs.value = []
  if (open && props.user) void load()
}, { immediate: true })

const handleSave = async () => {
  if (!props.user || !loaded.value || submitting.value || oldGroup.value) return
  submitting.value = true

  try {
    // 构建 allowed_groups：专属分组中被勾选的，以及开启限制后被勾选的公开分组。
    // 未开启限制时不写入公开分组，保持该表"额外授予"的原有语义。
    const allowedGroups = groupConfigs.value
      .filter((c) => c.isSelected && (c.isExclusive || restrictPublicGroups.value))
      .map((c) => c.groupId)

    // 构建 group_rates
    // - 有新专属倍率: 设置为该值
    // - 原本有专属倍率但现在被清空: 设置为 null（表示删除）
    // 当前面板只展示启用中的标准分组，提交时保留其他授权。
    const visibleIds = new Set(groupConfigs.value.map(c => c.groupId))
    for (const id of props.user.allowed_groups ?? []) {
      if (!visibleIds.has(id)) allowedGroups.push(id)
    }
    const groupRates: Record<number, number | null> = {}
    for (const c of groupConfigs.value) {
      const hadOriginalRate = originalGroupRates.value[c.groupId] !== undefined

      if (c.customRate !== null) {
        // 有专属倍率
        groupRates[c.groupId] = c.customRate
      } else if (hadOriginalRate) {
        // 原本有专属倍率，现在被清空，需要显式删除
        groupRates[c.groupId] = null
      }
    }

    await adminAPI.users.update(props.user.id, {
      allowed_groups: allowedGroups,
      restrict_public_groups: restrictPublicGroups.value,
      group_rates: !props.user.is_downstream && Object.keys(groupRates).length > 0 ? groupRates : undefined,
    })

    appStore.showSuccess(t('admin.users.groupConfigUpdated'))
    emit('success')
    emit('close')
  } catch (error) {
    appStore.showError(t('admin.users.failedToUpdateAllowedGroups'))
    console.error('Failed to update user group config:', error)
  } finally {
    submitting.value = false
  }
}
</script>
<template>
  <BusinessDrawer :open="show" :width="760" :busy="submitting || replacing" :title="`${t('admin.users.groupConfig')} · ${user?.email ?? ''}`" @close="oldGroup ? oldGroup = null : emit('close')">
    <AntSpin v-if="loading" />
    <AntAlert v-else-if="!loaded" type="warning" :message="t('admin.users.failedToLoadGroups')"><template #action><AntButton @click="load">{{ t('common.refresh') }}</AntButton></template></AntAlert>
    <GroupReplaceModal v-else-if="oldGroup" show :user="user" :old-group="oldGroup" :all-groups="groups" @busy="replacing = $event" @ready="canReplace = $event" @close="oldGroup = null" @success="emit('success'); emit('close')" />
    <template v-else>
      <div class="group-tools">
        <AntInput v-model:value="search" allow-clear :placeholder="t('common.search')"><template #prefix><SearchOutlined /></template></AntInput>
        <AntButton v-if="user?.is_downstream" :disabled="dirty" @click="emit('pricing', user)">{{ t('business.pricing') }}</AntButton>
      </div>
      <AntEmpty v-if="!sections.some(section => section.rows.length)" :description="t('admin.users.noStandardGroups')" />
      <template v-for="section in sections" :key="String(section.exclusive)">
        <section v-if="section.rows.length">
          <header>{{ t(section.exclusive ? 'admin.users.exclusiveGroups' : 'admin.users.publicGroups') }}
            <label v-if="!section.exclusive" :title="t('admin.users.restrictPublicGroupsHint')">{{ t('admin.users.restrictPublicGroups') }} <AntSwitch size="small" :checked="restrictPublicGroups" @change="toggleRestrictPublicGroups" /></label>
          </header>
          <div v-for="row in section.rows" :key="row.groupId" class="access-row">
            <AntCheckbox v-model:checked="row.isSelected" :disabled="!row.isExclusive && !restrictPublicGroups"><span class="group-name"><PlatformBrandIcon :platform="row.platform" />{{ row.groupName }}</span></AntCheckbox>
            <div class="rates" :class="{ 'downstream-rate': user?.is_downstream }"><small>{{ t('admin.users.defaultRate') }} {{ row.defaultRate }}×</small>
              <AntInputNumber v-if="!user?.is_downstream" :value="row.customRate ?? undefined" @update:value="v => row.customRate = v == null || v === '' ? null : Number(v)" :min="0" :placeholder="t('admin.users.customRate')" :aria-label="row.groupName + t('admin.users.customRate')" :controls="false" />
              <AntButton v-if="row.isExclusive && user?.allowed_groups?.includes(row.groupId)" size="small" type="link" :disabled="dirty" @click="oldGroup = groups.find(g => g.id === row.groupId) ?? null">{{ t('admin.users.replaceGroup') }}</AntButton>
            </div>
          </div>
        </section>
      </template>
    </template>
    <template #footer>
      <template v-if="!oldGroup">
        <small v-if="dirty">{{ t('admin.users.saveBeforeSwitch') }}</small>
        <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="!loaded || loading" :loading="submitting" @click="handleSave">{{ t('common.save') }}</AntButton>
      </template>
      <template v-else><AntButton :disabled="replacing" @click="oldGroup = null">{{ t('common.cancel') }}</AntButton><AntButton type="primary" html-type="submit" form="replace-user-group" :loading="replacing" :disabled="!canReplace">{{ t('admin.users.replaceGroupConfirm') }}</AntButton></template>
    </template>
  </BusinessDrawer>
</template>
<style scoped>
.group-tools,header,.access-row,.rates,.group-name { display:flex; align-items:center; gap:10px; }
header,.access-row { justify-content:space-between; flex-wrap:wrap; border-bottom:1px solid var(--ikun-line); padding:12px 0; }
header { margin-top:14px; }
small,header label { color:var(--ikun-muted); font-size:13px; }
.group-name { display:inline-flex; vertical-align:middle; overflow-wrap:anywhere; }
.rates { margin-left:auto; display:grid; grid-template-columns:minmax(126px,auto) 112px 90px; text-align:right; }
.rates.downstream-rate { grid-template-columns:auto 90px; }
.rates .ant-input-number { text-align:start; }
.access-row :deep(.ant-checkbox-wrapper) { min-width:0; max-width:100%; }
.access-row :deep(.ant-checkbox-wrapper-disabled .group-name) { color:var(--ikun-text); }
@media(max-width:680px) {
  .access-row { align-items:start; gap:8px; }
  .rates,.rates.downstream-rate { display:flex; flex-wrap:wrap; justify-content:flex-end; gap:6px; }
  .rates { width:100%; }
}
.rates .ant-input-number { width:112px; }
</style>
