<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { SaveOutlined, SendOutlined } from '@ant-design/icons-vue'
import dayjs, { type Dayjs } from 'dayjs'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import { adminAPI } from '@/api/admin'
import AnnouncementContent from '@/components/common/AnnouncementContent.vue'
import { useAppStore } from '@/stores/app'
import type { Announcement, AnnouncementStatus, CreateAnnouncementRequest, UpdateAnnouncementRequest } from '@/types'
import AnnouncementAdminDrawer from './AnnouncementAdminDrawer.vue'
import AnnouncementTargetingEditor from './AnnouncementTargetingEditor.vue'

const props = defineProps<{ open: boolean; announcement?: Announcement }>()
const emit = defineEmits<{ close: []; closed: []; saved: [created: boolean] }>()
const { t } = useI18n()
const appStore = useAppStore()
const original = props.announcement
const initialStatus = original?.status ?? 'draft'
const initialNotifyMode = original?.notify_mode || 'silent'
const readDate = (value?: string) => value ? dayjs(value) : undefined
const initialStartsAt = readDate(original?.starts_at)
const initialEndsAt = readDate(original?.ends_at)
const initial: CreateAnnouncementRequest = {
  title: original?.title ?? '',
  content: original?.content ?? '',
  status: initialStatus,
  notify_mode: initialNotifyMode,
  targeting: {
    any_of: (original?.targeting?.any_of ?? []).map(group => ({
      all_of: group.all_of?.map(condition => condition.type === 'balance'
        ? { ...condition, value: condition.value ?? 0 }
        : { ...condition, group_ids: [...(condition.group_ids ?? [])] }),
    })),
  },
  starts_at: initialStartsAt?.unix(),
  ends_at: initialEndsAt?.unix(),
}
const form = reactive({
  title: initial.title, content: initial.content, status: initialStatus,
  notifyMode: initialNotifyMode, startsAt: initialStartsAt, endsAt: initialEndsAt, targeting: initial.targeting,
})
const contentView = ref<'write' | 'preview'>('write')
const sending = ref<AnnouncementStatus>()
const error = ref('')
const confirmDiscard = ref(false)
watch(form, () => { error.value = '' })
const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const dateFormat = 'YYYY-MM-DD HH:mm'
const contentViews = computed(() => [
  { value: 'write', label: t('admin.announcements.write') },
  { value: 'preview', label: t('admin.announcements.preview') },
])
const statusOptions = computed(() => (['draft', 'active', 'archived'] as const).map(value => ({
  value, label: t('admin.announcements.statusLabels.' + value),
})))
const notifyOptions = computed(() => (['silent', 'popup'] as const).map(value => ({
  value, label: t('admin.announcements.notifyModeLabels.' + value),
})))
const busy = computed(() => sending.value !== undefined)
const publishing = computed(() => !original || (original.status !== 'active' && form.status === 'active'))
const primaryLabel = computed(() => {
  if (publishing.value) return t(form.startsAt?.isAfter(dayjs()) ? 'admin.announcements.schedulePublish' : 'admin.announcements.publish')
  if (form.status === 'draft') return t('admin.announcements.saveDraft')
  if (form.status === 'archived' && original?.status !== 'archived') return t('admin.announcements.archive')
  return t('common.save')
})

function payload(status: AnnouncementStatus): CreateAnnouncementRequest {
  return {
    title: form.title.trim(), content: form.content.trim(), status, notify_mode: form.notifyMode,
    targeting: form.targeting, starts_at: form.startsAt?.unix(), ends_at: form.endsAt?.unix(),
  }
}

function changes(next: CreateAnnouncementRequest): UpdateAnnouncementRequest {
  const update: UpdateAnnouncementRequest = {}
  if (next.title !== initial.title) update.title = next.title
  if (next.content !== initial.content) update.content = next.content
  if (next.status !== initial.status) update.status = next.status
  if (next.notify_mode !== initial.notify_mode) update.notify_mode = next.notify_mode
  if (JSON.stringify(next.targeting) !== JSON.stringify(initial.targeting)) update.targeting = next.targeting
  // 时间未改不写入；清空则用接口约定的 0。
  if (next.starts_at !== initial.starts_at) update.starts_at = next.starts_at ?? 0
  if (next.ends_at !== initial.ends_at) update.ends_at = next.ends_at ?? 0
  return update
}

function changeDate(key: 'startsAt' | 'endsAt', value: Dayjs | string | null | undefined) {
  if (typeof value !== 'string') form[key] = value?.startOf('minute')
}

function requestClose() {
  if (busy.value) return
  if (Object.keys(changes(payload(form.status))).length > 0) confirmDiscard.value = true
  else emit('close')
}

function validate(next: CreateAnnouncementRequest) {
  if (!next.title) return 'titleRequired'
  if (new TextEncoder().encode(next.title).length > 200) return 'titleTooLong'
  if (!next.content) return 'contentRequired'
  if ((next.starts_at !== undefined && (!Number.isFinite(next.starts_at) || next.starts_at <= 0)) ||
      (next.ends_at !== undefined && (!Number.isFinite(next.ends_at) || next.ends_at <= 0))) return 'dateInvalid'
  if (next.starts_at !== undefined && next.ends_at !== undefined && next.starts_at >= next.ends_at) return 'rangeInvalid'
  if (publishing.value && next.status === 'active' && next.ends_at !== undefined && next.ends_at <= dayjs().unix()) return 'endAlreadyPassed'
  const groups = next.targeting.any_of ?? []
  if (groups.length > 50 || groups.some(group => !group.all_of?.length || group.all_of.length > 50)) return 'rulesInvalid'
  for (const group of groups) {
    for (const condition of group.all_of ?? []) {
      if (condition.type === 'subscription' && !condition.group_ids?.length) return 'packageRequired'
      if (condition.type === 'balance' && !Number.isFinite(condition.value)) return 'balanceRequired'
    }
  }
}

async function save(status: AnnouncementStatus) {
  if (busy.value || confirmDiscard.value) return
  const next = payload(status)
  const issue = validate(next)
  if (issue) {
    error.value = t('admin.announcements.validation.' + issue)
    return
  }
  error.value = ''
  sending.value = status
  try {
    if (original) {
      const update = changes(next)
      if (Object.keys(update).length > 0) await adminAPI.announcements.update(original.id, update)
    } else {
      await adminAPI.announcements.create(next)
    }
    appStore.showSuccess(t(status === 'active' && publishing.value
      ? (form.startsAt?.isAfter(dayjs()) ? 'admin.announcements.scheduled' : 'admin.announcements.published')
      : 'admin.announcements.saved'))
    emit('saved', !original)
  } catch {
    error.value = t(original ? 'admin.announcements.failedToUpdate' : 'admin.announcements.failedToCreate')
  } finally {
    sending.value = undefined
  }
}
</script>

<template>
  <AnnouncementAdminDrawer :open="open" :width="720" :busy="busy" protect-draft
    :title="t(original ? 'admin.announcements.editAnnouncement' : 'admin.announcements.createAnnouncement')"
    @close="requestClose" @closed="emit('closed')">
    <form id="announcement-editor-form" class="announcement-editor" :inert="busy || confirmDiscard" @submit.prevent="save(form.status)">
      <div class="announcement-field">
        <label for="announcement-edit-title">{{ t('admin.announcements.form.title') }}</label>
        <AntInput id="announcement-edit-title" v-model:value="form.title" aria-required="true" :disabled="busy" />
      </div>
      <section class="announcement-editor-content">
        <div class="announcement-section-heading">
          <label id="announcement-editor-content-label" for="announcement-edit-content">{{ t('admin.announcements.form.content') }}</label>
          <AntSegmented v-model:value="contentView" size="small" :options="contentViews"
            :aria-label="t('admin.announcements.preview')" />
        </div>
        <AntTextarea v-if="contentView === 'write'" id="announcement-edit-content" v-model:value="form.content" :rows="8"
          :placeholder="t('admin.announcements.form.markdownPlaceholder')" aria-required="true" :disabled="busy" />
        <div v-else class="announcement-edit-preview" aria-labelledby="announcement-editor-content-label">
          <h3 v-if="form.title.trim()">{{ form.title }}</h3>
          <AnnouncementContent v-if="form.content.trim()" :content="form.content" />
          <p v-else class="announcement-caption">{{ t('admin.announcements.form.previewEmpty') }}</p>
        </div>
      </section>

      <section class="announcement-editor-section">
        <div class="announcement-section-heading"><h3>{{ t('admin.announcements.form.delivery') }}</h3></div>
        <div class="announcement-fields" :class="{ 'announcement-fields-create': !original }">
          <div v-if="original" class="announcement-field">
            <label for="announcement-edit-status">{{ t('admin.announcements.form.status') }}</label>
            <AntSelect id="announcement-edit-status" v-model:value="form.status" :options="statusOptions" />
          </div>
          <div class="announcement-field">
            <label for="announcement-edit-notify">{{ t('admin.announcements.form.notifyMode') }}</label>
            <AntSelect id="announcement-edit-notify" v-model:value="form.notifyMode" :options="notifyOptions"
              aria-describedby="announcement-notify-hint" />
            <p id="announcement-notify-hint" class="announcement-caption">
              {{ t(form.notifyMode === 'popup' ? 'admin.announcements.form.notifyModeHint' : 'admin.announcements.form.silentHint') }}
            </p>
          </div>
          <div class="announcement-field">
            <label for="announcement-edit-start">{{ t('admin.announcements.form.startsAt') }}</label>
            <AntDatePicker id="announcement-edit-start" :value="form.startsAt" :format="dateFormat"
              :show-time="{ format: 'HH:mm' }"
              :placeholder="t('admin.announcements.timeImmediate')" @update:value="value => changeDate('startsAt', value)" />
          </div>
          <div class="announcement-field">
            <label for="announcement-edit-end">{{ t('admin.announcements.form.endsAt') }}</label>
            <AntDatePicker id="announcement-edit-end" :value="form.endsAt" :format="dateFormat"
              :show-time="{ format: 'HH:mm' }"
              :placeholder="t('admin.announcements.timeNever')" @update:value="value => changeDate('endsAt', value)" />
          </div>
          <p v-if="timeZone" class="announcement-caption announcement-time-zone">
            {{ t('admin.announcements.form.localZone', { zone: timeZone }) }}
          </p>
        </div>
      </section>

      <section class="announcement-editor-section">
        <AnnouncementTargetingEditor v-model="form.targeting" />
      </section>
    </form>
    <template #footer>
      <AntAlert v-if="confirmDiscard" class="announcement-footer-alert" type="warning" show-icon
        :message="t('admin.announcements.discardPrompt')" />
      <AntAlert v-else-if="error" class="announcement-footer-alert" type="warning" show-icon :message="error" role="alert" />
      <div v-if="confirmDiscard" class="announcement-drawer-footer">
        <AntButton @click="confirmDiscard = false">{{ t('admin.announcements.keepEditing') }}</AntButton>
        <AntButton danger @click="emit('close')">{{ t('admin.announcements.discard') }}</AntButton>
      </div>
      <div v-else class="announcement-drawer-footer">
        <AntButton :disabled="busy" @click="requestClose">{{ t('common.cancel') }}</AntButton>
        <AntButton v-if="!original" :loading="sending === 'draft'" :disabled="busy && sending !== 'draft'" @click="save('draft')">
          <template #icon><SaveOutlined aria-hidden="true" /></template>{{ t('admin.announcements.saveDraft') }}
        </AntButton>
        <AntButton type="primary" :loading="sending === (original ? form.status : 'active')" :disabled="busy"
          @click="save(original ? form.status : 'active')">
          <template #icon><SendOutlined v-if="publishing" aria-hidden="true" /><SaveOutlined v-else aria-hidden="true" /></template>
          {{ primaryLabel }}
        </AntButton>
      </div>
    </template>
  </AnnouncementAdminDrawer>
</template>
