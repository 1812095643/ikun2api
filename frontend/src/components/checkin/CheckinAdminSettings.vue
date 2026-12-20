<script setup lang="ts">
import { CalendarOutlined, SaveOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntSpin from 'ant-design-vue/es/spin'
import { checkinAPI, type CheckinSettings } from '@/api/checkin'
import { useRewardSettings, validRewardAmount } from './useRewardSettings'

const defaults: CheckinSettings = { enabled: false, mode: 'fixed', fixed_amount: '0.1', random_min: '0.01', random_max: '0.1' }
const { form, saved, loading, saving, dirty, error, notice, load, save, reset } = useRewardSettings(
  defaults, checkinAPI.settings, checkinAPI.save, '签到设置已保存', validate,
)
const modes = [{ value: 'fixed', label: '固定金额' }, { value: 'random', label: '随机金额' }]

function validate(value: CheckinSettings) {
  if ([value.fixed_amount, value.random_min, value.random_max].some(amount => !validRewardAmount(amount, 8, 0.00000001, 1000000))) {
    return '签到金额须大于 0 且不超过 $1,000,000，最多 8 位小数。'
  }
  if (Number(value.random_min) > Number(value.random_max)) return '随机金额上限不能低于下限。'
  return ''
}
</script>

<template>
  <section class="checkin-rule" aria-labelledby="checkin-rule-title">
    <header class="checkin-rule-heading">
      <h2 id="checkin-rule-title"><CalendarOutlined aria-hidden="true" />每日签到</h2>
      <div v-if="saved && !loading" class="checkin-switch">
        <AntSwitch v-model:checked="form.enabled" :disabled="saving" aria-label="启用每日签到" />
        <span>{{ form.enabled === saved.enabled ? (saved.enabled ? '已开启' : '已关闭') : (form.enabled ? '待开启' : '待关闭') }}</span>
      </div>
    </header>
    <p class="reward-note">每人每天领一次，奖励计入余额；北京时间 00:00 重置。</p>
    <div v-if="loading" class="reward-loader"><AntSpin aria-label="正在读取签到设置" /></div>
    <AntAlert v-else-if="!saved" type="error" show-icon :message="error">
      <template #action><AntButton type="link" size="small" @click="load">重试</AntButton></template>
    </AntAlert>
    <form v-else class="reward-form checkin-rule-form" aria-label="每日签到奖励规则" @submit.prevent="save">
      <div class="reward-field-grid">
        <label class="reward-field" for="checkin-mode">奖励方式
          <AntSelect id="checkin-mode" v-model:value="form.mode" :options="modes" :disabled="saving" aria-label="奖励方式" />
        </label>
        <label v-if="form.mode === 'fixed'" class="reward-field" for="checkin-fixed">每次奖励
          <AntInput id="checkin-fixed" v-model:value="form.fixed_amount" prefix="$" inputmode="decimal" required :disabled="saving" />
        </label>
        <template v-else>
          <div class="checkin-range reward-field-grid">
            <label class="reward-field" for="checkin-min">随机下限
              <AntInput id="checkin-min" v-model:value="form.random_min" prefix="$" inputmode="decimal" required :disabled="saving" />
            </label>
            <label class="reward-field" for="checkin-max">随机上限
              <AntInput id="checkin-max" v-model:value="form.random_max" prefix="$" inputmode="decimal" required :disabled="saving" />
            </label>
          </div>
        </template>
      </div>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <div class="checkin-rule-footer">
        <span v-if="notice" class="checkin-success" role="status">{{ notice }}</span>
        <AntButton v-if="dirty" :disabled="saving" @click="reset">撤销修改</AntButton>
        <AntButton type="primary" html-type="submit" :loading="saving" :disabled="!dirty">
          <template #icon><SaveOutlined aria-hidden="true" /></template>保存签到规则
        </AntButton>
      </div>
    </form>
  </section>
</template>
