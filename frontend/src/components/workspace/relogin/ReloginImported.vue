<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import { DeleteOutlined, EditOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import DataTable from '@/components/common/DataTable.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { formatTime } from '@/api/workspace'
import type { ImportedAccount, ImportedPage } from '@/api/relogin'
import type { Column } from '@/components/common/types'

defineProps<{ result: ImportedPage | null; selected: string[]; busy?: boolean; loading?: boolean }>()
const emit = defineEmits<{ 'update:selected': [values: string[]]; page: [page: number]; view: [email: string]; remove: [email: string]; login: [email: string] }>()
const columns: Column[] = [
  { key: 'email', label: '账号邮箱' }, { key: 'auth_mode', label: '验证方式' }, { key: 'stored', label: '已存资料' },
  { key: 'updated_at', label: '更新时间' }, { key: 'last_used_at', label: '最近使用' }, { key: 'actions', label: '操作', align: 'center' }
]
</script>

<template>
  <DataTable :columns="columns" :data="result?.items || []" :loading="loading" row-key="email" selectable :selected-keys="selected"
    :selection-label="(row: ImportedAccount) => '选择 ' + row.email" :expandable-actions="false" @update:selected-keys="emit('update:selected', $event.map(String))">
    <template #cell-email="{ row }"><button type="button" class="vault-text" :disabled="busy" @click="emit('view', row.email)">{{ row.email }}</button></template>
    <template #cell-auth_mode="{ row }">{{ row.auth_mode === 'email_otp' ? '邮箱验证码' : '密码 / 2FA' }}</template>
    <template #cell-stored="{ row }">
      <div class="vault-tags"><AntTag v-if="row.has_password">密码</AntTag><AntTag v-if="row.has_mfa">2FA</AntTag><AntTag v-if="row.has_inbox">收件箱</AntTag></div>
    </template>
    <template #cell-updated_at="{ row }"><span class="vault-time">{{ formatTime(row.updated_at) }}</span></template>
    <template #cell-last_used_at="{ row }"><span class="vault-time">{{ formatTime(row.last_used_at) }}</span></template>
    <template #cell-actions="{ row }">
      <div class="vault-actions">
        <AntButton type="text" class="vault-primary" :disabled="busy" @click="emit('login', row.email)"><template #icon><ReloadOutlined /></template>重登</AntButton>
        <AntButton type="text" :disabled="busy" @click="emit('view', row.email)"><template #icon><EditOutlined /></template>编辑</AntButton>
        <AntButton type="text" danger :disabled="busy" @click="emit('remove', row.email)"><template #icon><DeleteOutlined /></template>删除</AntButton>
      </div>
    </template>
    <template #empty><AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂无匹配的 GPT 重登资料" /></template>
  </DataTable>
  <UsagePagination v-if="result" fixed-size :total="result.total" :page="result.page" :page-size="result.page_size" :loading="loading" @update:page="emit('page', $event)" />
</template>
