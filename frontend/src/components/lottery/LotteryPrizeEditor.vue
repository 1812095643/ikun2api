<script setup lang="ts">
import { computed } from 'vue'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import { lotteryMoney, prizeNames, type LotteryPrize, type PrizeKey } from '@/api/lottery'

const props = defineProps<{ minimumPrizes?: LotteryPrize[]; disabled?: boolean }>()
const prizes = defineModel<LotteryPrize[]>({ required: true })
const keys = Object.keys(prizeNames) as PrizeKey[]
const rows = computed(() => keys.map(key => ({
  key, prize: prizes.value.find(item => item.key === key), minimum: props.minimumPrizes?.find(item => item.key === key),
})))
const total = computed(() => prizes.value.reduce((sum, prize) => sum + Number(prize.amount || 0) * prize.count, 0))
const count = computed(() => prizes.value.reduce((sum, prize) => sum + prize.count, 0))

function toggle(key: PrizeKey, enabled: boolean) {
  prizes.value = enabled
    ? [...prizes.value, { key, amount: '1', count: 1 }]
    : prizes.value.filter(prize => prize.key !== key)
}

function change(key: PrizeKey, field: 'amount' | 'count', value: string) {
  prizes.value = prizes.value.map(prize => prize.key === key
    ? { ...prize, [field]: field === 'count' ? Number(value) : value }
    : prize)
}
</script>

<template>
  <section class="reward-form-section lottery-prize-panel">
    <header class="reward-section-heading">
      <h3>奖项设置</h3>
      <span>{{ count.toLocaleString() }} 个名额 · 总奖额 <strong><small>$</small>{{ lotteryMoney(total) }}</strong></span>
    </header>
    <div class="lottery-prize-grid">
      <div class="lottery-prize-grid-row lottery-prize-grid-header">
        <span>启用奖项</span><span>每人金额（$）</span><span>中奖人数</span>
      </div>
      <div v-for="{ key, minimum, prize } in rows" :key="key" class="lottery-prize-grid-row">
        <AntCheckbox :disabled="disabled || !!minimum" :checked="!!prize" @update:checked="toggle(key, $event)">{{ prizeNames[key] }}</AntCheckbox>
        <AntInput :value="prize?.amount || ''" type="number" :min="minimum?.amount ?? '0.00000001'" max="1000000" step="0.00000001"
          inputmode="decimal" :disabled="disabled || !prize" :required="!!prize" :aria-label="`${prizeNames[key]}金额`" placeholder="—"
          @update:value="change(key, 'amount', $event)" />
        <AntInput :value="prize?.count || ''" type="number" :min="minimum?.count ?? 1" max="100000" step="1"
          inputmode="numeric" :disabled="disabled || !prize" :required="!!prize" :aria-label="`${prizeNames[key]}人数`" placeholder="—"
          @update:value="change(key, 'count', $event)" />
      </div>
    </div>
  </section>
</template>
