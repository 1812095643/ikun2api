<script setup lang="ts">
import { GiftOutlined, SaveOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSwitch from 'ant-design-vue/es/switch'
import AntSpin from 'ant-design-vue/es/spin'
import { blindboxAPI, type BlindboxSettings } from '@/api/blindbox'
import { useRewardSettings, validRewardAmount } from './useRewardSettings'

const defaults: BlindboxSettings = { enabled: false, price: '2.5', minimum: '1', maximum: '10', draw_time: '21:00', usage_per_chance: '100' }
const { form, saved, loading, saving, dirty, error, notice, load, save, reset } = useRewardSettings(
  defaults, blindboxAPI.settings, blindboxAPI.save, '盲盒设置已保存', validate,
)

function validate(value: BlindboxSettings) {
  if (!validRewardAmount(value.usage_per_chance, 8, 0.00000001, 1000000)) return '每份解锁消费须大于 0 且不超过 1,000,000，最多 8 位小数。'
  if (!validRewardAmount(value.price, 2, 0.02, 999.99) || !validRewardAmount(value.minimum, 2, 0.01, 999.98) ||
      !validRewardAmount(value.maximum, 2, 0.03, 1000)) return '请检查售价和奖励金额，最多 2 位小数，奖励上限不超过 $1,000。'
  if (Number(value.minimum) >= Number(value.price) || Number(value.price) >= Number(value.maximum)) return '每份售价必须在最低奖励和最高奖励之间。'
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(value.draw_time)) return '请填写开奖时间（24 小时制）。'
  return ''
}
</script>

<template>
  <section class="checkin-rule" aria-labelledby="blindbox-rule-title">
    <header class="checkin-rule-heading">
      <h2 id="blindbox-rule-title"><GiftOutlined aria-hidden="true" />每日盲盒</h2>
      <div v-if="saved && !loading" class="checkin-switch">
        <AntSwitch v-model:checked="form.enabled" :disabled="saving" aria-label="启用每日盲盒" />
        <span>{{ form.enabled === saved.enabled ? (saved.enabled ? '已开启' : '已关闭') : (form.enabled ? '待开启' : '待关闭') }}</span>
      </div>
    </header>
    <p class="reward-note">关闭仅停止新购，已购份数保留。奖池余额全额返还。</p>
    <div v-if="loading" class="reward-loader"><AntSpin aria-label="正在读取盲盒设置" /></div>
    <AntAlert v-else-if="!saved" type="error" show-icon :message="error">
      <template #action><AntButton type="link" size="small" @click="load">重试</AntButton></template>
    </AntAlert>
    <form v-else class="reward-form checkin-rule-form" aria-label="每日盲盒奖励规则" @submit.prevent="save">
      <div class="reward-field-grid">
        <label class="reward-field" for="blindbox-price">每份售价
          <AntInput id="blindbox-price" v-model:value="form.price" prefix="$" inputmode="decimal" required :disabled="saving" />
        </label>
        <label class="reward-field" for="blindbox-usage-per-chance">每份解锁消费（额度）
          <AntInput id="blindbox-usage-per-chance" v-model:value="form.usage_per_chance" inputmode="decimal" required :disabled="saving" />
        </label>
        <label class="reward-field" for="blindbox-min">最低奖励
          <AntInput id="blindbox-min" v-model:value="form.minimum" prefix="$" inputmode="decimal" required :disabled="saving" />
        </label>
        <label class="reward-field" for="blindbox-max">最高奖励
          <AntInput id="blindbox-max" v-model:value="form.maximum" prefix="$" inputmode="decimal" required :disabled="saving" />
        </label>
        <label class="reward-field" for="blindbox-time">开奖时间（北京时间）
          <AntInput id="blindbox-time" v-model:value="form.draw_time" type="time" required :disabled="saving" />
        </label>
      </div>
      <p class="reward-note">解锁门槛保存后生效；售价、奖励及开奖时间从下一场生效。</p>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <div class="checkin-rule-footer">
        <span v-if="notice" class="checkin-success" role="status">{{ notice }}</span>
        <AntButton v-if="dirty" :disabled="saving" @click="reset">撤销修改</AntButton>
        <AntButton type="primary" html-type="submit" :loading="saving" :disabled="!dirty">
          <template #icon><SaveOutlined aria-hidden="true" /></template>保存盲盒规则
        </AntButton>
      </div>
    </form>
  </section>
</template>
