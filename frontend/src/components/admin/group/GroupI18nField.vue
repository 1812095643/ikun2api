<template>
  <div ref="fieldRef">
    <div class="group-i18n-label-row flex items-center justify-between gap-2">
      <label :for="controlId" class="input-label mb-0">{{ label }}</label>
      <AntDropdown v-model:open="menuOpen" :trigger="['click']" placement="bottomRight"
        :get-popup-container="getPopupContainer" destroy-popup-on-hide>
        <AntButton
          type="text"
          size="small"
          class="group-i18n-trigger"
          data-testid="group-i18n-menu"
          :aria-expanded="menuOpen"
          aria-haspopup="menu"
        >
          <template #icon><GlobalOutlined aria-hidden="true" /></template>
          <span>{{ activeLabel }}</span>
          <DownOutlined
            class="transition-transform duration-200"
            :class="{ 'rotate-180': menuOpen }"
            aria-hidden="true"
          />
        </AntButton>
        <template #overlay>
          <AntMenu v-if="menuOpen" :selected-keys="[activeLocale || 'default']">
            <AntMenuItem v-for="option in options" :key="option.code || 'default'"
              :data-locale="option.code || 'default'" @click="selectLocale(option.code)">
              <span class="group-i18n-option">
                <span>{{ option.label }}</span>
                <CheckOutlined v-if="option.active" aria-hidden="true" />
              </span>
            </AntMenuItem>
          </AntMenu>
        </template>
      </AntDropdown>
    </div>
    <AntTextarea
      v-if="multiline"
      v-bind="$attrs"
      :id="controlId"
      ref="controlRef"
      :value="currentValue"
      :required="required && !activeLocale"
      :placeholder="currentPlaceholder"
      @update:value="onInput"
    />
    <AntInput
      v-else
      v-bind="$attrs"
      :id="controlId"
      ref="controlRef"
      type="text"
      :value="currentValue"
      :required="required && !activeLocale"
      :placeholder="currentPlaceholder"
      @update:value="onInput"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckOutlined, DownOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntInput from 'ant-design-vue/es/input'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import AntMenu, { MenuItem as AntMenuItem } from 'ant-design-vue/es/menu'
import { availableLocales } from '@/i18n'
import type { GroupI18n } from '@/types'

// 透传的属性（rows、data-tour 等）落在输入控件上，而不是外层容器
defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<{
    label: string
    /** 默认内容，即分组自身的 name / description */
    modelValue: string
    /** 全部语言的译文；本组件只读写其中的 field 字段 */
    i18n: GroupI18n
    field: 'name' | 'description'
    multiline?: boolean
    /** 仅约束默认内容，译文始终可留空 */
    required?: boolean
    placeholder?: string
  }>(),
  { multiline: false, required: false, placeholder: '' }
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'update:i18n': [value: GroupI18n]
}>()

const { t } = useI18n()
const controlId = useId()

// 输入控件当前编辑的版本：空串为默认内容，其余为界面语言代码
const activeLocale = ref('')

const options = computed(() => [
  {
    code: '',
    label: t('admin.groups.i18nField.default'),
    active: activeLocale.value === ''
  },
  ...availableLocales.map((locale) => ({
    code: locale.code as string,
    label: t(
      props.i18n[locale.code]?.[props.field]
        ? 'admin.groups.i18nField.edit'
        : 'admin.groups.i18nField.add',
      { language: locale.name }
    ),
    active: activeLocale.value === locale.code
  }))
])

const activeLocaleName = computed(
  () => availableLocales.find((locale) => locale.code === activeLocale.value)?.name ?? ''
)

const activeLabel = computed(
  () => activeLocaleName.value || t('admin.groups.i18nField.default')
)

const currentValue = computed(() =>
  activeLocale.value ? (props.i18n[activeLocale.value]?.[props.field] ?? '') : props.modelValue
)

const currentPlaceholder = computed(() =>
  activeLocale.value
    ? t('admin.groups.i18nField.placeholder', { language: activeLocaleName.value })
    : props.placeholder
)

function onInput(value: string) {
  if (!activeLocale.value) {
    emit('update:modelValue', value)
    return
  }
  emit('update:i18n', {
    ...props.i18n,
    [activeLocale.value]: { ...props.i18n[activeLocale.value], [props.field]: value }
  })
}

const controlRef = ref<{ focus: () => void } | null>(null)

async function selectLocale(code: string) {
  menuOpen.value = false
  activeLocale.value = code
  await nextTick()
  controlRef.value?.focus()
}

const menuOpen = ref(false)
// 弹层挂到字段外层，避免其容器参与标题行的两端对齐。
const fieldRef = ref<HTMLElement | null>(null)
function getPopupContainer() {
  return fieldRef.value ?? document.body
}
</script>

<style scoped>
.group-i18n-label-row {
  min-height: 26px;
  margin-block-end: 5px;
}
.group-i18n-label-row > label.input-label { margin: 0; }
.group-i18n-trigger.ant-btn {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
  padding-inline: 6px;
  white-space: nowrap;
}
.group-i18n-trigger.ant-btn > :is(span, .anticon) { margin: 0; }
.group-i18n-trigger.ant-btn > .anticon:last-child { font-size: 10px; }
.group-i18n-option {
  display: grid;
  grid-template-columns: 1fr 14px;
  align-items: center;
  column-gap: 12px;
  white-space: nowrap;
}
</style>
