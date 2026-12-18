<script setup lang="ts">
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import type { BalanceMonitoring } from '@/api/upstreamBalances'

defineProps<{ disabled: boolean; unit?: string; bulk?: boolean }>()
const enabled = defineModel<boolean>('enabled', { required: true })
const interval = defineModel<BalanceMonitoring['interval_minutes']>('interval', { required: true })
const threshold = defineModel<number>('threshold', { required: true })
const recipients = defineModel<string>('recipients', { required: true })
</script>

<template>
  <section class="monitor-fields">
    <div class="switch-row">
      <label for="balance-monitor-enabled">余额监控</label>
      <AntSwitch id="balance-monitor-enabled" v-model:checked="enabled" :disabled="disabled" />
    </div>
    <template v-if="enabled || bulk">
      <div class="pair">
        <div>
          <label for="balance-monitor-interval">检查间隔（分钟）</label>
          <AntInputNumber id="balance-monitor-interval" v-model:value="interval" :min="5" :max="1440" :precision="0" :disabled="disabled" />
        </div>
        <div>
          <label for="balance-monitor-threshold">低余额阈值{{ unit ? `（${unit}）` : '' }}</label>
          <AntInputNumber id="balance-monitor-threshold" v-model:value="threshold" :min="0" :max="1e12" :disabled="disabled" />
        </div>
      </div>
      <div>
        <label for="balance-monitor-recipients">提醒邮箱</label>
        <AntTextarea id="balance-monitor-recipients" v-model:value="recipients" :disabled="disabled" :rows="3"
          placeholder="多个邮箱用逗号或换行分隔，最多 10 个" />
        <p>留空仅在列表提示。低于阈值时发送邮件，持续低余额不重复提醒。</p>
      </div>
    </template>
  </section>
</template>

<style scoped>
.monitor-fields { display: grid; gap: 16px; }
.switch-row { display: flex; justify-content: space-between; align-items: center; }
.pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.pair .ant-input-number { width: 100%; }
.monitor-fields label { display: block; margin-bottom: 6px; }
.switch-row label { margin-bottom: 0; }
p { margin: 6px 0 0; color: var(--ikun-muted); font-size: var(--ikun-text-xs); }
</style>
