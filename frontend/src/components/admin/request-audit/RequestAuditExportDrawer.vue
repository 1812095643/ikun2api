<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import type { useUserRequestAudit } from './useUserRequestAudit'
import { formatAuditBytes, formatAuditTime } from './auditDisplay'

const props = defineProps<{ workspace: ReturnType<typeof useUserRequestAudit>; active: boolean }>()
const { t } = useI18n()
const {
  exportsOpen, exporting, exportFormat, exportOptions, selectedConversationIDs, exportJobs, jobsLoading, jobsError,
  clearing, downloadingJobIDs, listError, statsError, section, total, groupStats, loading, groupLoading,
  closeExports, queueExport, refreshJobs, downloadExport,
} = props.workspace
const jobColors = { queued: 'default', running: 'processing', completed: 'success', failed: 'error' }
</script>

<template>
  <BusinessDrawer :open="active && exportsOpen" :title="t('admin.userRequestAudit.exportTitle')" :width="620" :busy="exporting || clearing" class="audit-drawer" @close="closeExports">
    <div class="audit-drawer-stack">
      <section class="audit-section">
        <div class="audit-actions justify-between">
          <span>{{ selectedConversationIDs.length ? t('admin.userRequestAudit.exportSelected', { count: selectedConversationIDs.length }) : t('admin.userRequestAudit.exportMatching') }}</span>
          <AntSelect v-model:value="exportFormat" :options="exportOptions" :aria-label="t('admin.userRequestAudit.exportFormat')" :disabled="exporting || clearing" />
        </div>
        <p class="audit-form-note">{{ t('admin.userRequestAudit.exportWarning') }}</p>
      </section>
      <section class="audit-section">
        <div class="audit-actions justify-between">
          <h3>{{ t('admin.userRequestAudit.exportJobs') }}</h3>
          <AntButton size="small" :loading="jobsLoading" :disabled="clearing" @click="refreshJobs">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
        </div>
        <AntAlert v-if="jobsError" type="error" show-icon :message="jobsError" />
        <div v-if="jobsLoading && !exportJobs.length" class="audit-loading"><AntSpin /></div>
        <AntEmpty v-else-if="!exportJobs.length && !jobsError" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.userRequestAudit.noExports')" />
        <ul v-else-if="exportJobs.length" class="audit-node-list">
          <li v-for="job in exportJobs" :key="job.id" class="audit-export-job">
            <div class="min-w-0">
              <div class="audit-actions">
                <span class="audit-numeric">{{ formatAuditTime(job.created_at) }}</span>
                <AntTag :color="jobColors[job.status]">{{ t('admin.userRequestAudit.jobStatus.' + job.status) }}</AntTag>
              </div>
              <small class="audit-cell-meta">
                {{ job.format.toUpperCase() }}.gz · {{ t('admin.userRequestAudit.exportRows', { count: job.rows }) }}
                <template v-if="job.size_bytes !== undefined"> · {{ formatAuditBytes(job.size_bytes) }}</template>
              </small>
              <small v-if="job.expires_at" class="audit-cell-meta">{{ t('admin.userRequestAudit.exportExpires') }}：{{ formatAuditTime(job.expires_at) }}</small>
              <AntAlert v-if="job.error" type="error" :message="job.error" class="mt-2" />
            </div>
            <AntButton v-if="job.status === 'completed'" size="small" :loading="downloadingJobIDs.includes(job.id)" :disabled="clearing" @click="downloadExport(job)">
              <template #icon><DownloadOutlined aria-hidden="true" /></template>{{ t('admin.userRequestAudit.download') }}
            </AntButton>
          </li>
        </ul>
      </section>
    </div>
    <template #footer>
      <AntButton :disabled="exporting || clearing" @click="closeExports">{{ t('common.close') }}</AntButton>
      <AntButton type="primary" :loading="exporting"
        :disabled="clearing || (!selectedConversationIDs.length && (section === 'records' ? !!listError || loading || !total : !!statsError || groupLoading || !groupStats.length))"
        @click="queueExport">{{ t('admin.userRequestAudit.createExport') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
