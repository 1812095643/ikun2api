<template>
  <section class="space-y-4 rounded-lg border border-gray-200 p-4 dark:border-dark-600">
    <h3 class="font-medium">OpenAI BPS · Access Token</h3>
    <div>
      <label for="bps-access-token" class="input-label">Access Token</label>
      <AntInput id="bps-access-token" v-model:value="draft.token" type="password" autocomplete="new-password" :required="!editing" :placeholder="editing ? t('admin.accounts.bps.keepToken') : 'access_token'" />
      <p class="input-hint">{{ t('admin.accounts.bps.tokenHint') }}</p>
    </div>
    <div>
      <label for="bps-account-id" class="input-label">ChatGPT Account ID</label>
      <AntInput id="bps-account-id" v-model:value="draft.accountId" :placeholder="t('admin.accounts.bps.accountHint')" />
      <p class="input-hint">{{ t('admin.accounts.bps.accountHint') }}</p>
    </div>
    <BPSCredentialStatus v-if="editing" :state="savedState" />
    <p v-if="editing && draft.token.trim()" class="input-hint">{{ t('admin.accounts.bps.newTokenPending') }}</p>
    <div>
      <label class="input-label">{{ t('admin.accounts.modelMapping') }}</label>
      <p class="input-hint">{{ t('admin.accounts.bps.modelsHint') }}</p>
      <div v-for="(row, index) in draft.models" :key="index" class="mt-2 flex items-center gap-2">
        <AntInput v-model:value="row.from" class="min-w-0" :aria-label="t('admin.accounts.bps.clientModel')" :placeholder="t('admin.accounts.bps.clientModel')" required />
        <span aria-hidden="true">→</span>
        <AntInput v-model:value="row.to" class="min-w-0" :aria-label="t('admin.accounts.bps.upstreamModel')" :placeholder="row.from" />
        <AntButton :aria-label="t('common.delete')" @click="draft.models.splice(index, 1)">×</AntButton>
      </div>
      <AntButton @click="draft.models.push({ from: '', to: '' })">{{ t('common.add') }}</AntButton>
    </div>
  </section>
</template>
<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { useI18n } from 'vue-i18n'
import type { BPSAccountDraft, BPSCredentialState } from '@/utils/openaiBps'
import { useBPSCredentialState } from '@/composables/useBPSCredentialState'
import BPSCredentialStatus from './BPSCredentialStatus.vue'
const props = defineProps<{ editing?: boolean; expiresAt?: string; credentialState?: BPSCredentialState; accountStatus?: string; schedulable?: boolean }>()
const { state: savedState } = useBPSCredentialState(() => ({ platform: 'openai_bps', credentials: { expires_at: props.expiresAt }, bps_credential_state: props.credentialState, status: props.accountStatus, schedulable: props.schedulable }))
const draft = defineModel<BPSAccountDraft>({ required: true })
const { t } = useI18n()
</script>
