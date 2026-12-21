<template>
  <div class="settings-divided-section" data-testid="email-blacklist-editor">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
      <div class="min-w-0">
        <label class="font-medium text-gray-900 dark:text-white">
          {{ t('admin.settings.registration.emailBlacklist.title') }}
        </label>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.registration.emailBlacklist.hint') }}
        </p>
        <p class="mt-2 text-sm" data-testid="email-blacklist-summary">
          <span v-if="loading" class="text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</span>
          <span v-else-if="loadError" class="text-red-600 dark:text-red-400">
            {{ t('admin.settings.registration.emailBlacklist.loadFailed') }}
            <AntButton type="link" class="ml-2 underline" @click="load">{{ t('admin.settings.registration.emailBlacklist.retry') }}</AntButton>
          </span>
          <span v-else class="text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.registration.emailBlacklist.count', { count: formatCount(savedEmails.length) }) }}
          </span>
        </p>
      </div>
      <div class="flex shrink-0 gap-2">
        <AntButton
          size="small"
          class="settings-icon-button"
          :disabled="loading || loadError || savedEmails.length === 0 || checking"
          data-testid="email-blacklist-check"
          @click="checkRegisteredUsers(savedEmails)"
        >
          <template #icon><Icon name="search" size="sm" /></template>
          {{ t('admin.settings.registration.emailBlacklist.checkUsers') }}
        </AntButton>
        <AntButton
          type="primary"
          size="small"
          :disabled="loading || loadError || checking"
          data-testid="email-blacklist-edit"
          @click="openEditor"
        >
          {{ t('admin.settings.registration.emailBlacklist.edit') }}
        </AntButton>
      </div>
    </div>

    <AntDrawer :open="editorOpen" :title="t('admin.settings.registration.emailBlacklist.editorTitle')" width="min(100vw, 680px)" root-class-name="downstream-drawer"
      :keyboard="false" :mask-closable="false" :closable="!saving && !checking" destroy-on-close @close="closeEditor">
      <div class="space-y-5">
        <section>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300" for="email-blacklist-bulk">
            {{ t('admin.settings.registration.emailBlacklist.bulkLabel') }}
          </label>
          <AntTextarea
            id="email-blacklist-bulk"
            v-model:value="bulkInput"
            :rows="5"
            class="mt-2 w-full font-mono text-sm"
            :placeholder="t('admin.settings.registration.emailBlacklist.bulkPlaceholder')"
            data-testid="email-blacklist-bulk-input"
          />
          <div class="mt-2 flex flex-wrap items-center gap-3">
            <AntButton
              size="small"
              class="settings-icon-button"
              :disabled="!bulkInput.trim()"
              data-testid="email-blacklist-bulk-add"
              @click="addBulk"
            >
              <template #icon><Icon name="plus" size="sm" /></template>
              {{ t('admin.settings.registration.emailBlacklist.bulkAdd') }}
            </AntButton>
            <span v-if="addResult" class="text-sm text-gray-600 dark:text-gray-400" data-testid="email-blacklist-add-result">
              {{
                t('admin.settings.registration.emailBlacklist.addResult', {
                  added: formatCount(addResult.added),
                  duplicates: formatCount(addResult.duplicates)
                })
              }}
            </span>
          </div>
          <p
            v-if="addResult && addResult.invalid.length > 0"
            class="mt-2 break-all text-sm text-amber-600 dark:text-amber-400"
            data-testid="email-blacklist-invalid"
          >
            {{
              t('admin.settings.registration.emailBlacklist.invalidResult', {
                count: formatCount(addResult.invalid.length),
                sample: invalidSample
              })
            }}
          </p>
        </section>

        <section>
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.settings.registration.emailBlacklist.listLabel', { count: formatCount(draft.length) }) }}
              <span
                v-if="pendingAdded > 0 || pendingRemoved > 0"
                class="ml-2 font-normal text-primary-600 dark:text-primary-400"
                data-testid="email-blacklist-pending"
              >
                {{
                  t('admin.settings.registration.emailBlacklist.pending', {
                    added: formatCount(pendingAdded),
                    removed: formatCount(pendingRemoved)
                  })
                }}
              </span>
            </div>
            <div class="flex items-center gap-2">
              <AntInput
                v-model:value="search"
                type="search"
                class="w-full text-sm sm:w-64"
                :placeholder="t('admin.settings.registration.emailBlacklist.searchPlaceholder')"
                data-testid="email-blacklist-search"
              />
              <AntButton
                size="small"
                class="shrink-0"
                :disabled="draft.length === 0"
                data-testid="email-blacklist-clear"
                @click="clearDraft"
              >
                {{ t('admin.settings.registration.emailBlacklist.clear') }}
              </AntButton>
            </div>
          </div>

          <div class="mt-2 max-h-80 overflow-y-auto rounded-lg border border-gray-200 dark:border-dark-600">
            <AntEmpty v-if="!filtered.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
              :description="t(draft.length ? 'admin.settings.registration.emailBlacklist.noMatch' : 'admin.settings.registration.emailBlacklist.empty')" />
            <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
              <li
                v-for="email in visible"
                :key="email"
                class="flex items-center justify-between gap-3 px-3 py-1.5"
                data-testid="email-blacklist-row"
              >
                <span class="min-w-0 truncate font-mono text-sm text-gray-800 dark:text-gray-200" :title="email">
                  {{ email }}
                  <AntTag v-if="!savedSet.has(email)" color="blue" class="ml-2">{{ t('admin.settings.registration.emailBlacklist.newTag') }}</AntTag>
                </span>
                <AntButton
                  type="text"
                  size="small"
                  danger
                  class="shrink-0 settings-icon-button"
                  :title="t('admin.settings.registration.emailBlacklist.remove')"
                  :aria-label="t('admin.settings.registration.emailBlacklist.remove')"
                  @click="removeEmail(email)"
                >
                  <template #icon><Icon name="x" size="sm" /></template>
                </AntButton>
              </li>
            </ul>
          </div>
          <p v-if="filtered.length > VISIBLE_LIMIT" class="mt-2 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.registration.emailBlacklist.truncated', { limit: VISIBLE_LIMIT, total: formatCount(filtered.length) }) }}
          </p>
          <AntAlert v-if="draft.length > maxEntries" type="error" show-icon data-testid="email-blacklist-too-many" class="mt-2"
            :message="t('admin.settings.registration.emailBlacklist.tooMany', { max: formatCount(maxEntries) })" />
        </section>
      </div>

      <template #footer>
        <div class="settings-card-actions justify-end">
          <AntButton :disabled="saving" @click="closeEditor">
            {{ t('common.cancel') }}
          </AntButton>
          <AntButton
            type="primary"
            :disabled="!dirty || draft.length > maxEntries" :loading="saving"
            data-testid="email-blacklist-save"
            @click="save"
          >
            {{ saving ? t('common.saving') : t('admin.settings.registration.emailBlacklist.save') }}
          </AntButton>
        </div>
      </template>
    </AntDrawer>

    <AntModal :open="discardConfirmOpen" :title="t('admin.settings.registration.emailBlacklist.discardTitle')" :z-index="1050"
      :mask-closable="false" :ok-button-props="{ danger: true }"
      :ok-text="t('admin.settings.registration.emailBlacklist.discardConfirm')" :cancel-text="t('admin.settings.registration.emailBlacklist.discardCancel')"
      @ok="discardDraft" @cancel="discardConfirmOpen = false">
      {{ t('admin.settings.registration.emailBlacklist.discardMessage', {
        added: formatCount(pendingAdded), removed: formatCount(pendingRemoved)
      }) }}
    </AntModal>

    <AntDrawer :open="disableDialogOpen" :title="t('admin.settings.registration.emailBlacklist.disableTitle')" :z-index="1040"
      width="min(100vw, 540px)" root-class-name="downstream-drawer" :keyboard="!disabling" destroy-on-close
      :mask-closable="false" :closable="!disabling" @close="closeDisableDialog">
      <div class="space-y-3">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('admin.settings.registration.emailBlacklist.disableMessage', { count: formatCount(matchedUsers.length) }) }}
        </p>
        <ul
          class="max-h-72 divide-y divide-gray-100 overflow-y-auto rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-600"
          data-testid="email-blacklist-matched-users"
        >
          <li v-for="user in matchedUsers" :key="user.id" class="flex items-center justify-between gap-3 px-3 py-1.5 text-sm">
            <span class="min-w-0 truncate font-mono text-gray-800 dark:text-gray-200" :title="user.email">{{ user.email }}</span>
            <span class="shrink-0 text-xs text-gray-500 dark:text-gray-400">
              <template v-if="user.username">{{ user.username }} · </template>#{{ user.id }}
            </span>
          </li>
        </ul>
      </div>
      <template #footer>
        <div class="settings-card-actions justify-end">
          <AntButton :disabled="disabling" @click="closeDisableDialog">
            {{ t('admin.settings.registration.emailBlacklist.disableLater') }}
          </AntButton>
          <AntButton
            danger
            :disabled="disabling"
            data-testid="email-blacklist-disable-confirm"
            @click="disableMatchedUsers"
          >
            {{ t('admin.settings.registration.emailBlacklist.disableConfirm', { count: formatCount(matchedUsers.length) }) }}
          </AntButton>
        </div>
      </template>
    </AntDrawer>
  </div>
</template>

<script setup lang="ts">

import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntTag from 'ant-design-vue/es/tag'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import type { BlacklistedEmailUser } from '@/api/admin/users'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores'
import { extractApiErrorMessage } from '@/utils/apiError'
import { mergeIntoBlacklist, parseBlacklistInput } from '@/utils/registrationEmailBlacklist'

const VISIBLE_LIMIT = 200
const INVALID_SAMPLE_LIMIT = 10
const DISABLE_BATCH_SIZE = 1000

const { t, locale } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const loadError = ref(false)
const savedEmails = ref<string[]>([])
const maxEntries = ref(20000)

const editorOpen = ref(false)
const draft = ref<string[]>([])
const bulkInput = ref('')
const search = ref('')
const saving = ref(false)
const discardConfirmOpen = ref(false)
const addResult = ref<{ added: number; duplicates: number; invalid: string[] } | null>(null)

const checking = ref(false)
const disableDialogOpen = ref(false)
const disabling = ref(false)
const matchedUsers = ref<BlacklistedEmailUser[]>([])

const savedSet = computed(() => new Set(savedEmails.value))
const draftSet = computed(() => new Set(draft.value))
const pendingAdded = computed(() => draft.value.filter((email) => !savedSet.value.has(email)).length)
const pendingRemoved = computed(() => savedEmails.value.filter((email) => !draftSet.value.has(email)).length)
const dirty = computed(() => pendingAdded.value > 0 || pendingRemoved.value > 0)

const filtered = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  if (!keyword) {
    return draft.value
  }
  return draft.value.filter((email) => email.includes(keyword))
})
const visible = computed(() => filtered.value.slice(0, VISIBLE_LIMIT))
const invalidSample = computed(() => {
  const invalid = addResult.value?.invalid ?? []
  const sample = invalid.slice(0, INVALID_SAMPLE_LIMIT).join(', ')
  return invalid.length > INVALID_SAMPLE_LIMIT ? `${sample} …` : sample
})

function formatCount(value: number): string {
  return value.toLocaleString(locale.value)
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const result = await adminAPI.settings.getRegistrationEmailBlacklist()
    savedEmails.value = result.emails ?? []
    if (result.max > 0) {
      maxEntries.value = result.max
    }
  } catch (error) {
    loadError.value = true
    console.error('Failed to load registration email blacklist:', error)
  } finally {
    loading.value = false
  }
}

function openEditor() {
  draft.value = [...savedEmails.value]
  bulkInput.value = ''
  search.value = ''
  addResult.value = null
  editorOpen.value = true
}

function closeEditor() {
  if (saving.value) {
    return
  }
  if (dirty.value) {
    discardConfirmOpen.value = true
    return
  }
  editorOpen.value = false
}

function discardDraft() {
  discardConfirmOpen.value = false
  editorOpen.value = false
}

function addBulk() {
  const parsed = parseBlacklistInput(bulkInput.value)
  const merged = mergeIntoBlacklist(draft.value, parsed.valid)
  draft.value = merged.list
  addResult.value = {
    added: merged.added.length,
    duplicates: parsed.duplicates + merged.duplicates,
    invalid: parsed.invalid
  }
  bulkInput.value = parsed.invalid.join('\n')
  search.value = ''
}

function removeEmail(email: string) {
  draft.value = draft.value.filter((item) => item !== email)
}

function clearDraft() {
  draft.value = []
  search.value = ''
}

async function save() {
  saving.value = true
  let added: string[] = []
  try {
    const result = await adminAPI.settings.updateRegistrationEmailBlacklist(draft.value)
    savedEmails.value = result.emails ?? []
    added = result.added ?? []
    appStore.showSuccess(
      t('admin.settings.registration.emailBlacklist.saved', { count: formatCount(savedEmails.value.length) })
    )
    editorOpen.value = false
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
    return
  } finally {
    saving.value = false
  }
  if (added.length > 0) {
    await checkRegisteredUsers(added, { silentWhenNone: true })
  }
}

async function checkRegisteredUsers(emails: string[], options: { silentWhenNone?: boolean } = {}) {
  if (emails.length === 0) {
    return
  }
  checking.value = true
  try {
    const result = await adminAPI.users.findBlacklistedEmailUsers(emails)
    matchedUsers.value = result.items ?? []
    if (matchedUsers.value.length > 0) {
      disableDialogOpen.value = true
    } else if (!options.silentWhenNone) {
      appStore.showInfo(t('admin.settings.registration.emailBlacklist.noActiveMatches'))
    }
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    checking.value = false
  }
}

function closeDisableDialog() {
  if (disabling.value) {
    return
  }
  disableDialogOpen.value = false
}

// 分批提交；失败时弹窗只保留尚未提交的用户，重试从断点继续（已禁用的用户后端会跳过）。
async function disableMatchedUsers() {
  disabling.value = true
  let affected = 0
  try {
    while (matchedUsers.value.length > 0) {
      const batch = matchedUsers.value.slice(0, DISABLE_BATCH_SIZE)
      const result = await adminAPI.users.batchDisable(batch.map((user) => user.id))
      affected += result.affected
      matchedUsers.value = matchedUsers.value.slice(batch.length)
    }
    appStore.showSuccess(
      t('admin.settings.registration.emailBlacklist.disabled', { count: formatCount(affected) })
    )
    disableDialogOpen.value = false
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    disabling.value = false
  }
}

onMounted(load)
</script>
