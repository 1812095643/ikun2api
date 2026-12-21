<template>
  <div class="system-settings-panel settings-backup">
    <section id="settings-section-backup-s3" class="system-settings-section" tabindex="-1">
      <SettingsSectionCard :title="t('admin.backup.s3.title')">
        <template #description>
          {{ t('admin.backup.s3.descriptionPrefix') }}
          <AntButton type="link" size="small" class="settings-inline-link" @click="showR2Guide = true">Cloudflare R2</AntButton>
          {{ t('admin.backup.s3.descriptionSuffix') }}
        </template>
        <div class="settings-form-grid">
          <div>
            <label class="input-label" for="backup-s3-endpoint">{{ t('admin.backup.s3.endpoint') }}</label>
            <AntInput id="backup-s3-endpoint" v-model:value="s3Form.endpoint" placeholder="https://<account_id>.r2.cloudflarestorage.com" />
          </div>
          <div>
            <label class="input-label" for="backup-s3-region">{{ t('admin.backup.s3.region') }}</label>
            <AntInput id="backup-s3-region" v-model:value="s3Form.region" placeholder="auto" />
          </div>
          <div>
            <label class="input-label" for="backup-s3-bucket">{{ t('admin.backup.s3.bucket') }}</label>
            <AntInput id="backup-s3-bucket" v-model:value="s3Form.bucket" />
          </div>
          <div>
            <label class="input-label" for="backup-s3-prefix">{{ t('admin.backup.s3.prefix') }}</label>
            <AntInput id="backup-s3-prefix" v-model:value="s3Form.prefix" placeholder="backups/" />
          </div>
          <div>
            <label class="input-label" for="backup-s3-access-key">{{ t('admin.backup.s3.accessKeyId') }}</label>
            <AntInput id="backup-s3-access-key" v-model:value="s3Form.access_key_id" />
          </div>
          <div>
            <label class="input-label" for="backup-s3-secret">{{ t('admin.backup.s3.secretAccessKey') }}</label>
            <AntInput id="backup-s3-secret" v-model:value="s3Form.secret_access_key" type="password"
              autocomplete="new-password" :placeholder="s3SecretConfigured ? t('admin.backup.s3.secretConfigured') : ''" />
          </div>
        </div>
        <AntCheckbox id="backup-s3-path-style" v-model:checked="s3Form.force_path_style" class="mt-3">{{ t('admin.backup.s3.forcePathStyle') }}</AntCheckbox>
        <template #footer>
          <AntButton :loading="testingS3" @click="testS3">{{ t('admin.backup.s3.testConnection') }}</AntButton>
          <AntButton type="primary" :loading="savingS3" @click="saveS3Config">{{ t('common.save') }}</AntButton>
        </template>
      </SettingsSectionCard>
    </section>

    <section id="settings-section-backup-images" class="system-settings-section" tabindex="-1">
      <SettingsSectionCard :title="t('admin.backup.imageStorage.title')" :description="t('admin.backup.imageStorage.description')">
        <template #actions>
          <label class="settings-switch-label" for="backup-images-enabled">
            <span>{{ t('admin.backup.imageStorage.enabled') }}</span>
            <AntSwitch id="backup-images-enabled" v-model:checked="imageStorageForm.enabled" :aria-label="t('admin.backup.imageStorage.enabled')" />
          </label>
        </template>
        <AntCheckbox id="backup-image-reuse-s3" v-model:checked="imageStorageForm.reuse_backup_s3">{{ t('admin.backup.imageStorage.reuseBackupS3') }}</AntCheckbox>
        <div class="settings-form-grid mt-3">
          <div>
            <label class="input-label" for="backup-image-bucket">{{ t('admin.backup.imageStorage.bucket') }}</label>
            <AntInput id="backup-image-bucket" v-model:value="imageStorageForm.bucket"
              :placeholder="imageStorageForm.reuse_backup_s3 ? t('admin.backup.imageStorage.bucketInherited') : ''" />
          </div>
          <div>
            <label class="input-label" for="backup-image-prefix">{{ t('admin.backup.imageStorage.prefix') }}</label>
            <AntInput id="backup-image-prefix" v-model:value="imageStorageForm.prefix" placeholder="images/" />
          </div>
          <template v-if="!imageStorageForm.reuse_backup_s3">
            <div>
              <label class="input-label" for="backup-image-endpoint">{{ t('admin.backup.s3.endpoint') }}</label>
              <AntInput id="backup-image-endpoint" v-model:value="imageStorageForm.endpoint" placeholder="https://<account_id>.r2.cloudflarestorage.com" />
            </div>
            <div>
              <label class="input-label" for="backup-image-region">{{ t('admin.backup.s3.region') }}</label>
              <AntInput id="backup-image-region" v-model:value="imageStorageForm.region" placeholder="auto" />
            </div>
            <div>
              <label class="input-label" for="backup-image-access-key">{{ t('admin.backup.s3.accessKeyId') }}</label>
              <AntInput id="backup-image-access-key" v-model:value="imageStorageForm.access_key_id" />
            </div>
            <div>
              <label class="input-label" for="backup-image-secret">{{ t('admin.backup.s3.secretAccessKey') }}</label>
              <AntInput id="backup-image-secret" v-model:value="imageStorageForm.secret_access_key" type="password"
                autocomplete="new-password" :placeholder="imageStorageSecretConfigured ? t('admin.backup.s3.secretConfigured') : ''" />
            </div>
            <AntCheckbox v-model:checked="imageStorageForm.force_path_style" class="settings-form-wide">{{ t('admin.backup.s3.forcePathStyle') }}</AntCheckbox>
          </template>
          <div>
            <label class="input-label" for="backup-image-url">{{ t('admin.backup.imageStorage.publicBaseUrl') }}</label>
            <AntInput id="backup-image-url" v-model:value="imageStorageForm.public_base_url"
              :placeholder="t('admin.backup.imageStorage.publicBaseUrlPlaceholder')" />
          </div>
          <div>
            <label class="input-label" for="backup-image-expiry">{{ t('admin.backup.imageStorage.presignExpiryHours') }}</label>
            <AntInput id="backup-image-expiry" v-model:value.number="imageStorageForm.presign_expiry_hours" type="number" min="1" />
          </div>
        </div>
        <template #footer>
          <AntButton :loading="testingImageStorage" @click="testImageStorage">{{ t('admin.backup.s3.testConnection') }}</AntButton>
          <AntButton type="primary" :loading="savingImageStorage" @click="saveImageStorageConfig">{{ t('common.save') }}</AntButton>
        </template>
      </SettingsSectionCard>
    </section>

    <section id="settings-section-backup-schedule" class="system-settings-section" tabindex="-1" data-testid="backup-schedule">
      <SettingsSectionCard :title="t('admin.backup.schedule.title')" :description="t('admin.backup.schedule.description')">
        <template #actions>
          <label class="settings-switch-label" for="backup-schedule-enabled">
            <span>{{ t('admin.backup.schedule.enabled') }}</span>
            <AntSwitch id="backup-schedule-enabled" v-model:checked="scheduleForm.enabled" :aria-label="t('admin.backup.schedule.enabled')" />
          </label>
        </template>
        <div class="settings-form-grid">
          <div class="settings-form-wide">
            <label class="input-label" for="backup-cron">{{ t('admin.backup.schedule.cronExpr') }}</label>
            <AntInput id="backup-cron" v-model:value="scheduleForm.cron_expr" class="backup-cron" placeholder="0 2 * * *" aria-describedby="backup-cron-hint" />
            <p id="backup-cron-hint" class="settings-hint">{{ t('admin.backup.schedule.cronHint') }}</p>
          </div>
          <h3 class="settings-form-wide settings-subheading">{{ t('admin.backup.schedule.ordinaryRetention') }}</h3>
          <div>
            <label class="input-label" for="backup-retain-days">{{ t('admin.backup.schedule.retainDays') }}</label>
            <AntInput id="backup-retain-days" v-model:value.number="scheduleForm.retain_days" data-testid="backup-retain-days" type="number" min="0" step="1" aria-describedby="backup-retain-days-hint" />
            <p id="backup-retain-days-hint" class="settings-hint">{{ t('admin.backup.schedule.retainDaysHint') }}</p>
          </div>
          <div>
            <label class="input-label" for="backup-retain-count">{{ t('admin.backup.schedule.retainCount') }}</label>
            <AntInput id="backup-retain-count" v-model:value.number="scheduleForm.retain_count" data-testid="backup-retain-count" type="number" min="0" step="1" aria-describedby="backup-retain-count-hint" />
            <p id="backup-retain-count-hint" class="settings-hint">{{ t('admin.backup.schedule.retainCountHint') }}</p>
          </div>
        </div>
        <p class="settings-hint">{{ t('admin.backup.schedule.ordinaryHint') }}</p>
        <BackupArchiveSettings v-model="archiveForm" />
        <AntAlert v-if="scheduleValidationError" class="mt-4" type="error" show-icon :message="scheduleValidationError" />
        <AntAlert v-else class="mt-4" type="info" show-icon :message="t('admin.backup.schedule.preview')" :description="retentionPreview" aria-live="polite" />
        <template #footer>
          <AntButton type="primary" :loading="savingSchedule" :disabled="!!scheduleValidationError" @click="saveSchedule">{{ t('common.save') }}</AntButton>
        </template>
      </SettingsSectionCard>
    </section>

    <section id="settings-section-backup-records" class="system-settings-section" tabindex="-1">
      <SettingsSectionCard :title="t('admin.backup.operations.title')" :description="t('admin.backup.operations.description')">
        <div class="settings-card-actions backup-record-actions">
          <label class="settings-switch-label" for="backup-manual-expiry">
            <span>{{ t('admin.backup.operations.expireDays') }}</span>
            <AntInput id="backup-manual-expiry" v-model:value.number="manualExpireDays" class="backup-expiry-input" type="number" min="0" />
          </label>
          <AntButton :loading="loadingBackups" @click="loadBackups">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
          <AntButton type="primary" :loading="creatingBackup" @click="createBackup">
            <template #icon><PlusOutlined /></template>
            {{ creatingBackup ? t('admin.backup.operations.backing') : t('admin.backup.operations.createBackup') }}
          </AntButton>
        </div>
        <AntTable :columns="backupColumns" :data-source="backups" row-key="id" size="small"
          :pagination="false" :loading="loadingBackups" :scroll="{ x: 'max-content' }">
          <template #emptyText><AntEmpty :description="t('admin.backup.empty')" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" /></template>
          <template #bodyCell="{ column, record }">
            <code v-if="column.key === 'id'" class="backup-id" :title="record.id">{{ record.id }}</code>
            <AntTag v-else-if="column.key === 'status'" class="m-0" :color="STATUS_COLORS[record.status as BackupRecord['status']]">
              {{ record.status === 'running' && record.progress ? t('admin.backup.progress.' + record.progress) : t('admin.backup.status.' + record.status) }}
            </AntTag>
            <template v-else-if="column.key === 'file'">
              {{ record.file_name || '—' }}
              <AntTag v-if="record.monthly_archive" class="ml-1" color="blue">{{ t('admin.backup.archive.badge') }}</AntTag>
              <p v-if="record.monthly_archive" class="settings-hint">{{ record.monthly_archive.dates.join(' / ') }}</p>
            </template>
            <template v-else-if="column.key === 'size'">{{ formatSize(record.size_bytes) }}</template>
            <template v-else-if="column.key === 'parts'">{{ record.parts?.length || (record.status === 'running' ? '-' : 1) }}</template>
            <template v-else-if="column.key === 'expires'">{{ retentionLabel(record as BackupRecord) }}</template>
            <template v-else-if="column.key === 'trigger'">
              {{ t(record.triggered_by === 'scheduled' ? 'admin.backup.trigger.scheduled' : 'admin.backup.trigger.manual') }}
            </template>
            <template v-else-if="column.key === 'started'">{{ formatDate(record.started_at) }}</template>
            <div v-else-if="column.key === 'actions'" class="backup-row-actions">
              <AntButton v-if="record.status === 'completed'" type="text" size="small" @click="downloadBackup(record.id)">{{ t('admin.backup.actions.download') }}</AntButton>
              <AntButton v-if="record.status === 'completed'" type="text" size="small" :loading="restoringId === record.id"
                @click="pendingRestoreId = record.id">{{ t('admin.backup.actions.restore') }}</AntButton>
              <AntButton v-if="record.status !== 'running'" type="text" size="small" danger @click="pendingDelete = record as BackupRecord">{{ t('common.delete') }}</AntButton>
            </div>
          </template>
        </AntTable>
      </SettingsSectionCard>
    </section>
  </div>

  <BusinessDrawer :open="showR2Guide" :title="t('admin.backup.r2Guide.title')" :width="600" @close="showR2Guide = false">
    <div class="settings-guide space-y-4">
      <p class="settings-hint">{{ t('admin.backup.r2Guide.intro') }}</p>
      <section v-for="(count, index) in [3, 4]" :key="index">
        <h3 class="settings-subheading">{{ index + 1 }}. {{ t(r2GuideSteps[index] + '.title') }}</h3>
        <ol class="ml-5 mt-1 list-decimal space-y-1">
          <li v-for="line in count" :key="line">{{ t(r2GuideSteps[index] + '.line' + line) }}</li>
        </ol>
        <AntAlert v-if="index === 1" class="mt-2" type="warning" show-icon :message="t('admin.backup.r2Guide.step2.warning')" />
      </section>
      <section>
        <h3 class="settings-subheading">3. {{ t('admin.backup.r2Guide.step3.title') }}</h3>
        <p class="settings-hint">{{ t('admin.backup.r2Guide.step3.desc') }}</p>
        <code class="settings-subpanel mt-2 block break-all">https://&lt;{{ t('admin.backup.r2Guide.step3.accountId') }}&gt;.r2.cloudflarestorage.com</code>
      </section>
      <section>
        <h3 class="settings-subheading">4. {{ t('admin.backup.r2Guide.step4.title') }}</h3>
        <AntDescriptions class="mt-2" size="small" :column="1" bordered>
          <AntDescriptionsItem v-for="row in r2ConfigRows" :key="row.field" :label="row.field">
            <code class="break-all">{{ row.value }}</code>
          </AntDescriptionsItem>
        </AntDescriptions>
      </section>
      <AntAlert type="info" show-icon :message="t('admin.backup.r2Guide.freeTier')" />
    </div>
  </BusinessDrawer>

  <BusinessDrawer :open="downloadPartsModalOpen" :title="t('admin.backup.actions.downloadParts')" :width="460" @close="closeDownloadParts">
    <p class="settings-hint mb-3">{{ t('admin.backup.actions.downloadPartsHint') }}</p>
    <AntList :data-source="downloadParts" size="small" bordered>
      <template #renderItem="{ item }">
        <AntListItem>
          <span>{{ t('admin.backup.actions.partLabel', { index: item.index }) }} <small class="settings-muted ml-2">{{ formatSize(item.size_bytes) }}</small></span>
          <AntButton size="small" :href="item.url" rel="noopener">{{ t('admin.backup.actions.download') }}</AntButton>
        </AntListItem>
      </template>
    </AntList>
  </BusinessDrawer>

  <AntModal :open="!!pendingRestoreId" :title="t('admin.backup.actions.restore')" :mask-closable="false"
    :ok-text="t('admin.backup.actions.restore')" :cancel-text="t('common.cancel')"
    :ok-button-props="{ disabled: !restorePassword, danger: true }" @ok="confirmRestore" @cancel="closeRestore">
    <AntAlert type="warning" show-icon :message="t('admin.backup.actions.restoreConfirm')" />
    <label class="input-label mt-3" for="backup-restore-password">{{ t('admin.backup.actions.restorePasswordPrompt') }}</label>
    <AntInput id="backup-restore-password" v-model:value="restorePassword" type="password" autocomplete="current-password" @press-enter="confirmRestore" />
  </AntModal>

  <AntModal :open="!!pendingDelete" :title="t('common.delete')" :mask-closable="false"
    :ok-text="t('common.delete')" :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }"
    :confirm-loading="deletingBackup" :keyboard="!deletingBackup" :closable="!deletingBackup" @ok="removeBackup" @cancel="closeDelete">
    <p>{{ t(pendingDelete?.monthly_archive ? 'admin.backup.archive.deleteConfirm' : 'admin.backup.actions.deleteConfirm') }}</p>
  </AntModal>
  <TotpStepUpDialog :controller="backupStepUp" drawer />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDescriptions, { DescriptionsItem as AntDescriptionsItem } from 'ant-design-vue/es/descriptions'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntList, { ListItem as AntListItem } from 'ant-design-vue/es/list'
import AntModal from 'ant-design-vue/es/modal'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import SettingsSectionCard from './settings/SettingsSectionCard.vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import { useAppStore } from '@/stores'
import type {
  BackupS3Config,
  BackupScheduleConfig,
  BackupMonthlyArchiveConfig,
  BackupRecord,
  BackupDownloadPart,
  ImageStorageConfig,
} from '@/api/admin/backup'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import BackupArchiveSettings from '@/components/admin/BackupArchiveSettings.vue'

const { t } = useI18n()
const r2GuideSteps = ['admin.backup.r2Guide.step1', 'admin.backup.r2Guide.step2']
const appStore = useAppStore()
const backupStepUp = useStepUp()

// 敏感操作被 2FA 门控拦截时的统一提示。
function reportStepUpBlocked(error: unknown): boolean {
  if (!isStepUpBlocked(error)) return false
  appStore.showError(
    stepUpBlockReason(error) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
      ? t('stepUp.adminApiKeyForbidden')
      : t('stepUp.notEnabled')
  )
  return true
}

// S3 config
const s3Form = ref<BackupS3Config>({
  endpoint: '',
  region: 'auto',
  bucket: '',
  access_key_id: '',
  secret_access_key: '',
  prefix: 'backups/',
  force_path_style: false,
})
const s3SecretConfigured = ref(false)
const savingS3 = ref(false)
const testingS3 = ref(false)

// Async image object storage. Shares the S3 client with backups, so the default is
// to reuse the credentials configured above and only differ by prefix.
const imageStorageForm = ref<ImageStorageConfig>({
  enabled: false,
  reuse_backup_s3: true,
  bucket: '',
  prefix: 'images/',
  public_base_url: '',
  presign_expiry_hours: 24,
  max_download_bytes: 33554432,
  endpoint: '',
  region: 'auto',
  access_key_id: '',
  secret_access_key: '',
  force_path_style: false,
})
const imageStorageSecretConfigured = ref(false)
const savingImageStorage = ref(false)
const testingImageStorage = ref(false)

// Schedule config
const scheduleForm = ref<BackupScheduleConfig>({
  enabled: false,
  cron_expr: '0 2 * * *',
  retain_days: 14,
  retain_count: 10,
})
const savingSchedule = ref(false)
const archiveForm = ref<BackupMonthlyArchiveConfig>({ enabled: false, days: [1], include_month_end: false, retain_count: 0 })
// Disabling hides the archive parameters, so a save while disabled keeps the
// persisted parameters and only turns the rule off.
const savedArchive = ref<BackupMonthlyArchiveConfig>(cloneArchive(archiveForm.value))
const archivePayload = computed<BackupMonthlyArchiveConfig>(() =>
  archiveForm.value.enabled ? cloneArchive(archiveForm.value) : { ...cloneArchive(savedArchive.value), enabled: false },
)
function cloneArchive(config: BackupMonthlyArchiveConfig): BackupMonthlyArchiveConfig {
  return { ...config, days: [...config.days] }
}
const scheduleValidationError = computed(() => {
  const counts = [scheduleForm.value.retain_days, scheduleForm.value.retain_count]
  if (archiveForm.value.enabled) counts.push(archiveForm.value.retain_count)
  if (!counts.every(value => Number.isSafeInteger(value) && value >= 0)) {
    return t('admin.backup.archive.invalidRetention')
  }
  if (archiveForm.value.enabled && !archiveForm.value.days.length && !archiveForm.value.include_month_end) {
    return t('admin.backup.archive.selectDates')
  }
  return ''
})
const retentionPreview = computed(() => {
  if (scheduleValidationError.value) return scheduleValidationError.value
  const { retain_days: days, retain_count: count } = scheduleForm.value
  const ordinary = days > 0 && count > 0
    ? t('admin.backup.schedule.previewBoth', { days, count })
    : days > 0 ? t('admin.backup.schedule.previewDays', { days })
      : count > 0 ? t('admin.backup.schedule.previewCount', { count }) : t('admin.backup.schedule.previewUnlimited')
  if (!archiveForm.value.enabled) return ordinary
  const dates = [
    ...[...archiveForm.value.days].sort((a, b) => a - b).map(day => t('admin.backup.archive.day', { day })),
    ...(archiveForm.value.include_month_end ? [t('admin.backup.archive.monthEnd')] : []),
  ].join(', ')
  const retention = archiveForm.value.retain_count === 0 ? t('admin.backup.archive.forever') : t('admin.backup.archive.retainLatest', { count: archiveForm.value.retain_count })
  return `${ordinary} ${t('admin.backup.archive.preview', { dates, retention })}`
})

// Backups
const backups = ref<BackupRecord[]>([])
const loadingBackups = ref(false)
const creatingBackup = ref(false)
const restoringId = ref('')
const manualExpireDays = ref(14)
const downloadParts = ref<BackupDownloadPart[]>([])
const downloadPartsModalOpen = ref(false)
const pendingRestoreId = ref('')
const restorePassword = ref('')
const pendingDelete = ref<BackupRecord | null>(null)
const deletingBackup = ref(false)
const STATUS_COLORS: Record<BackupRecord['status'], string> = { pending: 'default', running: 'processing', completed: 'success', failed: 'error' }
const backupColumns = computed<ColumnsType<BackupRecord>>(() => [
  { key: 'id', title: 'ID' },
  { key: 'status', title: t('admin.backup.columns.status') },
  { key: 'file', title: t('admin.backup.columns.fileName') },
  { key: 'size', title: t('admin.backup.columns.size'), align: 'right' },
  { key: 'parts', title: t('admin.backup.columns.parts'), align: 'right' },
  { key: 'expires', title: t('admin.backup.columns.expiresAt') },
  { key: 'trigger', title: t('admin.backup.columns.triggeredBy') },
  { key: 'started', title: t('admin.backup.columns.startedAt') },
  { key: 'actions', title: t('admin.backup.columns.actions'), align: 'right' },
])

// Polling
const pollingTimer = ref<ReturnType<typeof setInterval> | null>(null)
const restoringPollingTimer = ref<ReturnType<typeof setInterval> | null>(null)
const MAX_POLL_COUNT = 900

function updateRecordInList(updated: BackupRecord) {
  const idx = backups.value.findIndex(r => r.id === updated.id)
  if (idx >= 0) {
    backups.value[idx] = updated
  }
}

function startPolling(backupId: string) {
  stopPolling()
  let count = 0
  pollingTimer.value = setInterval(async () => {
    if (count++ >= MAX_POLL_COUNT) {
      stopPolling()
      creatingBackup.value = false
      appStore.showWarning(t('admin.backup.operations.backupRunning'))
      return
    }
    try {
      const record = await adminAPI.backup.getBackup(backupId)
      updateRecordInList(record)
      if (record.status === 'completed' || record.status === 'failed') {
        stopPolling()
        creatingBackup.value = false
        if (record.status === 'completed') {
          appStore.showSuccess(t('admin.backup.operations.backupCreated'))
        } else {
          appStore.showError(record.error_message || t('admin.backup.operations.backupFailed'))
        }
        await loadBackups()
      }
    } catch {
      // 轮询失败时不中断
    }
  }, 2000)
}

function stopPolling() {
  if (pollingTimer.value) {
    clearInterval(pollingTimer.value)
    pollingTimer.value = null
  }
}

function startRestorePolling(backupId: string) {
  stopRestorePolling()
  let count = 0
  restoringPollingTimer.value = setInterval(async () => {
    if (count++ >= MAX_POLL_COUNT) {
      stopRestorePolling()
      restoringId.value = ''
      appStore.showWarning(t('admin.backup.operations.restoreRunning'))
      return
    }
    try {
      const record = await adminAPI.backup.getBackup(backupId)
      updateRecordInList(record)
      if (record.restore_status === 'completed' || record.restore_status === 'failed') {
        stopRestorePolling()
        restoringId.value = ''
        if (record.restore_status === 'completed') {
          appStore.showSuccess(t('admin.backup.actions.restoreSuccess'))
        } else {
          appStore.showError(record.restore_error || t('admin.backup.operations.restoreFailed'))
        }
        await loadBackups()
      }
    } catch {
      // 轮询失败时不中断
    }
  }, 2000)
}

function stopRestorePolling() {
  if (restoringPollingTimer.value) {
    clearInterval(restoringPollingTimer.value)
    restoringPollingTimer.value = null
  }
}

function handleVisibilityChange() {
  if (document.hidden) {
    stopPolling()
    stopRestorePolling()
  } else {
    // 标签页恢复时刷新列表，检查是否仍有活跃操作
    loadBackups().then(() => {
      const running = backups.value.find(r => r.status === 'running')
      if (running) {
        creatingBackup.value = true
        startPolling(running.id)
      }
      const restoring = backups.value.find(r => r.restore_status === 'running')
      if (restoring) {
        restoringId.value = restoring.id
        startRestorePolling(restoring.id)
      }
    })
  }
}

// R2 guide
const showR2Guide = ref(false)
const r2ConfigRows = computed(() => [
  { field: t('admin.backup.s3.endpoint'), value: 'https://<account_id>.r2.cloudflarestorage.com' },
  { field: t('admin.backup.s3.region'), value: 'auto' },
  { field: t('admin.backup.s3.bucket'), value: t('admin.backup.r2Guide.step4.bucketValue') },
  { field: t('admin.backup.s3.prefix'), value: 'backups/' },
  { field: 'Access Key ID', value: t('admin.backup.r2Guide.step4.fromStep2') },
  { field: 'Secret Access Key', value: t('admin.backup.r2Guide.step4.fromStep2') },
  { field: t('admin.backup.s3.forcePathStyle'), value: t('admin.backup.r2Guide.step4.unchecked') },
])

async function loadS3Config() {
  try {
    const cfg = await adminAPI.backup.getS3Config()
    s3Form.value = {
      endpoint: cfg.endpoint || '',
      region: cfg.region || 'auto',
      bucket: cfg.bucket || '',
      access_key_id: cfg.access_key_id || '',
      secret_access_key: '',
      prefix: cfg.prefix || 'backups/',
      force_path_style: cfg.force_path_style,
    }
    s3SecretConfigured.value = Boolean(cfg.access_key_id)
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveS3Config() {
  savingS3.value = true
  try {
    await backupStepUp.run(() => adminAPI.backup.updateS3Config(s3Form.value))
    appStore.showSuccess(t('admin.backup.s3.saved'))
    await loadS3Config()
  } catch (error) {
    if (isStepUpCancelled(error)) {
      savingS3.value = false
      return
    }
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingS3.value = false
  }
}

async function loadImageStorageConfig() {
  try {
    const { config, secret_configured } = await adminAPI.backup.getImageStorageConfig()
    imageStorageForm.value = {
      ...config,
      prefix: config.prefix || 'images/',
      region: config.region || 'auto',
      secret_access_key: '',
    }
    imageStorageSecretConfigured.value = secret_configured
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveImageStorageConfig() {
  savingImageStorage.value = true
  try {
    await backupStepUp.run(() => adminAPI.backup.updateImageStorageConfig(imageStorageForm.value))
    appStore.showSuccess(t('admin.backup.imageStorage.saved'))
    await loadImageStorageConfig()
  } catch (error) {
    if (isStepUpCancelled(error)) {
      savingImageStorage.value = false
      return
    }
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingImageStorage.value = false
  }
}

async function testImageStorage() {
  testingImageStorage.value = true
  try {
    const result = await adminAPI.backup.testImageStorageConnection(imageStorageForm.value)
    if (result.ok) {
      appStore.showSuccess(result.message || t('admin.backup.s3.testSuccess'))
    } else {
      appStore.showError(result.message || t('admin.backup.s3.testFailed'))
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    testingImageStorage.value = false
  }
}

async function testS3() {
  testingS3.value = true
  try {
    const result = await adminAPI.backup.testS3Connection(s3Form.value)
    if (result.ok) {
      appStore.showSuccess(result.message || t('admin.backup.s3.testSuccess'))
    } else {
      appStore.showError(result.message || t('admin.backup.s3.testFailed'))
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    testingS3.value = false
  }
}

async function loadSchedule() {
  try {
    const cfg = await adminAPI.backup.getSchedule()
    scheduleForm.value = {
      enabled: cfg.enabled,
      cron_expr: cfg.cron_expr || '0 2 * * *',
      retain_days: cfg.retain_days ?? 14,
      retain_count: cfg.retain_count ?? 10,
    }
    archiveForm.value = {
      enabled: cfg.monthly_archive?.enabled ?? false,
      days: cfg.monthly_archive?.days ?? [1],
      include_month_end: cfg.monthly_archive?.include_month_end ?? false,
      retain_count: cfg.monthly_archive?.retain_count ?? 0,
    }
    savedArchive.value = cloneArchive(archiveForm.value)
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveSchedule() {
  if (scheduleValidationError.value) return
  savingSchedule.value = true
  try {
    const archive = archivePayload.value
    await adminAPI.backup.updateSchedule({ ...scheduleForm.value, monthly_archive: archive })
    savedArchive.value = cloneArchive(archive)
    appStore.showSuccess(t('admin.backup.schedule.saved'))
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingSchedule.value = false
  }
}

async function loadBackups() {
  loadingBackups.value = true
  try {
    const result = await adminAPI.backup.listBackups()
    backups.value = result.items || []
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    loadingBackups.value = false
  }
}

async function createBackup() {
  creatingBackup.value = true
  try {
    const record = await backupStepUp.run(() => adminAPI.backup.createBackup({ expire_days: manualExpireDays.value }))
    // 插入到列表顶部
    backups.value.unshift(record)
    startPolling(record.id)
  } catch (error: any) {
    if (isStepUpCancelled(error)) {
      creatingBackup.value = false
      return
    }
    if (reportStepUpBlocked(error)) {
      creatingBackup.value = false
      return
    }
    if (error?.response?.status === 409) {
      appStore.showWarning(t('admin.backup.operations.alreadyInProgress'))
    } else {
      appStore.showError(error?.message || t('errors.networkError'))
    }
    creatingBackup.value = false
  }
}

async function downloadBackup(id: string) {
  try {
    const result = await backupStepUp.run(() => adminAPI.backup.getDownloadURL(id))
    if (result.parts && result.parts.length > 0) {
      downloadParts.value = result.parts
      downloadPartsModalOpen.value = true
      return
    }
    if (!result.url) {
      throw new Error(t('admin.backup.actions.downloadFailed'))
    }
    // 预签名 URL 带 attachment disposition，同页 anchor 导航直接触发下载；
    // 不用 window.open：step-up 弹窗 await 会耗尽瞬态用户激活，新标签页会被浏览器拦截。
    const link = document.createElement('a')
    link.href = result.url
    link.rel = 'noopener'
    link.click()
  } catch (error) {
    if (isStepUpCancelled(error)) return
    if (reportStepUpBlocked(error)) return
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

function closeDownloadParts() {
  downloadPartsModalOpen.value = false
  downloadParts.value = []
}

function closeRestore() {
  pendingRestoreId.value = ''
  restorePassword.value = ''
}

async function confirmRestore() {
  const id = pendingRestoreId.value
  const password = restorePassword.value
  if (!id || !password) return
  closeRestore()
  restoringId.value = id
  try {
    const record = await backupStepUp.run(() => adminAPI.backup.restoreBackup(id, password))
    updateRecordInList(record)
    startRestorePolling(id)
  } catch (error: any) {
    restoringId.value = ''
    if (isStepUpCancelled(error)) return
    if (reportStepUpBlocked(error)) return
    // apiClient 拦截器把 HTTP 错误归一化为顶层 { status } 平面对象（无 response 字段）
    if (error?.status === 409 || error?.response?.status === 409) {
      appStore.showWarning(t('admin.backup.operations.restoreRunning'))
    } else {
      appStore.showError(error?.message || t('errors.networkError'))
    }
  }
}

function closeDelete() {
  if (!deletingBackup.value) pendingDelete.value = null
}

async function removeBackup() {
  const record = pendingDelete.value
  if (!record || deletingBackup.value) return
  deletingBackup.value = true
  try {
    await adminAPI.backup.deleteBackup(record.id, !!record.monthly_archive)
    pendingDelete.value = null
    appStore.showSuccess(t('admin.backup.actions.deleted'))
    await loadBackups()
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    deletingBackup.value = false
  }
}

function retentionLabel(record: BackupRecord) {
  if (record.monthly_archive) {
    const count = record.monthly_archive.retain_count
    return count === 0 ? t('admin.backup.archive.forever') : t('admin.backup.archive.retainLatest', { count })
  }
  return record.expires_at ? formatDate(record.expires_at) : t('admin.backup.neverExpire')
}

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function formatDate(value?: string): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

onMounted(async () => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
  await Promise.all([loadS3Config(), loadImageStorageConfig(), loadSchedule(), loadBackups()])

  // 如果有正在 running 的备份，恢复轮询
  const runningBackup = backups.value.find(r => r.status === 'running')
  if (runningBackup) {
    creatingBackup.value = true
    startPolling(runningBackup.id)
  }
  const restoringBackup = backups.value.find(r => r.restore_status === 'running')
  if (restoringBackup) {
    restoringId.value = restoringBackup.id
    startRestorePolling(restoringBackup.id)
  }
})

onBeforeUnmount(() => {
  stopPolling()
  stopRestorePolling()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>
