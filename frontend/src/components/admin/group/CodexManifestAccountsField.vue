<template>
  <div class="border-t border-gray-200 pt-4 mt-4 dark:border-dark-400">
    <div class="mb-3 flex items-start justify-between gap-3">
      <div class="min-w-0 flex-1">
        <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t("admin.groups.codexModelsManifest.title") }}
        </label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t("admin.groups.codexModelsManifest.hint") }}
        </p>
      </div>
      <AntSwitch size="small"
        data-testid="codex-manifest-toggle"
        :aria-label="t('admin.groups.codexModelsManifest.enable')"
        :checked="config.enabled"
        @update:checked="emitUpdate({ enabled: Boolean($event) })"
      />
    </div>

    <div v-if="config.enabled">
      <p
        v-if="config.enabled"
        class="mb-2 text-xs text-gray-500 dark:text-gray-400"
      >
        {{ t("admin.groups.codexModelsManifest.enabledHint") }}
      </p>

      <label :for="accountSelectId" class="input-label">
        {{ t("admin.groups.codexModelsManifest.accounts") }}
      </label>

      <AntSelect
        :id="accountSelectId"
        class="w-full"
        mode="multiple"
        label-in-value
        show-search
        :auto-clear-search-value="false"
        :filter-option="false"
        :value="selectedAccounts"
        :search-value="searchKeyword"
        :options="searchResults.map(({ id, name }) => ({ value: id, label: name }))"
        :loading="searching"
        :placeholder="t('admin.groups.codexModelsManifest.searchPlaceholder')"
        :aria-label="t('admin.groups.codexModelsManifest.accounts')"
        data-testid="codex-manifest-search"
        @update:value="setAccounts"
        @search="searchAccounts"
        @dropdown-visible-change="onDropdownVisibleChange"
      >
        <template #option="{ label, value }">
          {{ label }} <span class="ml-2 text-xs opacity-70">#{{ value }}</span>
        </template>
        <template #notFoundContent>
          <AntSpin v-if="searching" size="small" />
          <span v-else data-testid="codex-manifest-search-empty">{{ t("admin.groups.codexModelsManifest.searchEmpty") }}</span>
        </template>
      </AntSelect>

      <!-- 回退子开关 -->
      <div class="mt-3 flex items-start justify-between gap-3">
        <div class="min-w-0 flex-1">
          <label class="text-sm text-gray-700 dark:text-gray-300">
            {{ t("admin.groups.codexModelsManifest.fallback") }}
          </label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.groups.codexModelsManifest.fallbackHint") }}
          </p>
        </div>
        <AntSwitch size="small"
          data-testid="codex-manifest-fallback-toggle"
          :aria-label="t('admin.groups.codexModelsManifest.fallback')"
          :checked="config.fallback_to_scheduler"
          @update:checked="emitUpdate({ fallback_to_scheduler: Boolean($event) })"
        />
      </div>

      <p
        v-if="showValidationError"
        class="mt-2 text-xs text-red-600 dark:text-red-400"
        role="alert"
        data-testid="codex-manifest-validation-error"
      >
        {{ t("admin.groups.codexModelsManifest.selectAtLeastOne") }}
      </p>
    </div>
    <p v-else class="text-xs text-gray-500 dark:text-gray-400">
      {{ t("admin.groups.codexModelsManifest.disabledHint") }}
    </p>

    <!-- Independent of pinned accounts: also applies to scheduler discovery. -->
    <div class="mt-3 flex items-start justify-between gap-3">
      <div class="min-w-0 flex-1">
        <label class="text-sm text-gray-700 dark:text-gray-300">
          {{ t("admin.groups.codexModelsManifest.keepHiddenAutoModes") }}
        </label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t("admin.groups.codexModelsManifest.keepHiddenAutoModesHint") }}
        </p>
      </div>
      <AntSwitch size="small"
        data-testid="codex-manifest-keep-hidden-auto-modes-toggle"
        :aria-label="t('admin.groups.codexModelsManifest.keepHiddenAutoModes')"
        :checked="config.keep_hidden_auto_modes ?? false"
        @update:checked="emitUpdate({ keep_hidden_auto_modes: Boolean($event) })"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import AntSelect from "ant-design-vue/es/select";
import AntSpin from "ant-design-vue/es/spin";
import AntSwitch from "ant-design-vue/es/switch";
import { useKeyedDebouncedSearch } from "@/composables/useKeyedDebouncedSearch";
import { adminAPI } from "@/api/admin";
import type { CodexModelsManifestConfig } from "@/types";

interface SimpleAccount {
  id: number;
  name: string;
}

const props = defineProps<{
  groupId: number;
  modelValue: CodexModelsManifestConfig;
  /** 已选账号 ID → 名称映射；无法解析的 ID 以 #<id> 展示 */
  accountNames?: Record<number, string>;
}>();

const emit = defineEmits<{
  (event: "update:modelValue", value: CodexModelsManifestConfig): void;
}>();

const { t } = useI18n();
const accountSelectId = useId();

// 本次会话内新选账号的名称缓存：props.accountNames 只覆盖打开对话框时已存的
// ID，搜索新选的账号名称由组件自己记住，避免标签闪现 #<id>。
const localNames = ref<Record<number, string>>({});

const config = computed(() => props.modelValue);

const emitUpdate = (patch: Partial<CodexModelsManifestConfig>) => {
  emit("update:modelValue", { ...props.modelValue, ...patch });
};

const accountLabel = (id: number) =>
  props.accountNames?.[id] ?? localNames.value[id] ?? `#${id}`;

const searchKeyword = ref("");
const searchResults = ref<SimpleAccount[]>([]);
const searching = ref(false);
const showValidationError = ref(false);
const selectedAccounts = computed(() =>
  config.value.account_ids.map(id => ({ value: id, label: accountLabel(id) })),
);

const searchRunner = useKeyedDebouncedSearch<SimpleAccount[]>({
  delay: 300,
  search: async (keyword, { signal }) => {
    const res = await adminAPI.accounts.list(
      1,
      20,
      {
        search: keyword,
        platform: "openai",
        group: String(props.groupId),
      },
      { signal },
    );
    return res.items.map((account) => ({
      id: account.id,
      name: account.name,
    }));
  },
  onSuccess: (_key, result) => {
    searchResults.value = result;
    searching.value = false;
  },
  onError: () => {
    searchResults.value = [];
    searching.value = false;
  },
});

const searchAccounts = (keyword: string) => {
  searchKeyword.value = keyword;
  searchResults.value = [];
  searching.value = true;
  searchRunner.trigger("codex-manifest", keyword);
};

const onDropdownVisibleChange = (open: boolean) => {
  if (open && !searchResults.value.length && !searching.value) {
    searchAccounts(searchKeyword.value);
  }
};

const setAccounts = (value: unknown) => {
  if (!Array.isArray(value)) return;
  const ids: number[] = [];
  for (const item of value) {
    if (typeof item?.value !== "number") continue;
    ids.push(item.value);
    if (typeof item.label === "string") localNames.value[item.value] = item.label;
  }
  emitUpdate({ account_ids: ids });
  if (ids.length > 0) showValidationError.value = false;
};

/** 校验：开启后至少一个账号。返回是否通过；不通过时展示错误提示。 */
const validate = (): boolean => {
  if (props.modelValue.enabled && props.modelValue.account_ids.length === 0) {
    showValidationError.value = true;
    return false;
  }
  showValidationError.value = false;
  return true;
};

const resetValidation = () => {
  showValidationError.value = false;
};

defineExpose({ validate, resetValidation });
</script>
