<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { CheckCircleOutlined, RocketOutlined, SaveOutlined, TeamOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput, { Textarea as AntTextArea } from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { lotteryMoney, type LotteryActivity, type LotterySpec } from '@/api/lottery'
import { useLotteryEditor } from '@/composables/workspace/useLotteryEditor'
import LotteryAudienceEditor from './LotteryAudienceEditor.vue'
import LotteryPrizeEditor from './LotteryPrizeEditor.vue'

const props = defineProps<{ activity: LotteryActivity | null; busy: boolean; error: string }>()
const emit = defineEmits<{ save: [spec: LotterySpec, publish: boolean]; close: [] }>()
const live = computed(() => props.activity?.status === 'open')
const hasEntries = computed(() => live.value && Boolean(props.activity?.entry_count))
const minCapacity = computed(() => form.value.draw_mode === 'time' ? 0 : Math.max(1, props.activity?.entry_count ?? 0))
const drawModes = [
  { value: 'time', label: '定时开奖' },
  { value: 'full', label: '人满开奖' },
  { value: 'either', label: '人满或到时开奖' },
]
const { form, formElement, preview, previewBusy, validationError, check, submission } =
  useLotteryEditor(props.activity, () => props.busy)
const confirming = shallowRef<'publish' | 'update' | null>(null)
watch(preview, result => {
  if (!result && confirming.value === 'publish') confirming.value = null
})

function close() {
  if (!props.busy && !confirming.value) emit('close')
}

function saveDraft() {
  const spec = submission()
  if (!spec) return
  if (live.value) confirming.value = 'update'
  else emit('save', spec, false)
}

async function reviewPublish() {
  if (await check()) confirming.value = 'publish'
}

function confirm() {
  const publish = confirming.value === 'publish'
  const spec = submission(publish)
  confirming.value = null
  if (spec) emit('save', spec, publish)
}
</script>

<template>
  <BusinessDrawer open :title="live ? '调整抽奖' : activity ? '编辑抽奖' : '发起抽奖'" :width="760"
    :busy="busy || !!confirming" class="reward-admin-drawer" @close="close">
    <form ref="formElement" class="reward-form lottery-editor-form" aria-label="抽奖设置" @submit.prevent="saveDraft">
      <AntAlert v-if="hasEntries" type="info" show-icon message="已有用户报名：报名开始和统计日期锁定，已有奖项只可增加金额或名额。" />
      <section class="reward-form-section">
        <h3>基本信息</h3>
        <div class="lottery-editor-basics">
          <label class="reward-field" for="lottery-title">活动名称
            <AntInput id="lottery-title" v-model:value="form.title" :maxlength="80" required placeholder="填写活动名称" :disabled="busy" />
          </label>
          <label class="reward-field" for="lottery-description">活动说明
            <AntTextArea id="lottery-description" v-model:value="form.description" :maxlength="1500"
              :auto-size="{ minRows: 2, maxRows: 5 }" placeholder="选填，对参与者可见" :disabled="busy" />
          </label>
        </div>
      </section>
      <section class="reward-form-section">
        <header class="reward-section-heading"><h3>报名与开奖</h3><span>北京时间</span></header>
        <div class="reward-field-grid">
          <label class="reward-field" for="lottery-draw-mode">开奖方式
            <AntSelect id="lottery-draw-mode" v-model:value="form.draw_mode" :options="drawModes" aria-label="开奖方式" :disabled="busy" />
          </label>
          <label class="reward-field" for="lottery-capacity">{{ form.draw_mode === 'time' ? '报名上限（0 为不限）' : '开奖人数' }}
            <AntInput id="lottery-capacity" :value="form.capacity ?? ''" type="number" :min="minCapacity" max="100000" step="1"
              inputmode="numeric" required :disabled="busy" @update:value="form.capacity = $event === '' ? null : Number($event)" />
          </label>
          <label class="reward-field" for="lottery-start">报名开始
            <AntInput id="lottery-start" v-model:value="form.start_at" type="datetime-local" :disabled="busy || hasEntries" required />
          </label>
          <label v-if="form.draw_mode !== 'full'" class="reward-field" for="lottery-draw">开奖时间
            <AntInput id="lottery-draw" :value="form.draw_at ?? ''" type="datetime-local" :min="form.start_at"
              :disabled="busy" required @update:value="form.draw_at = $event" />
          </label>
        </div>
      </section>

      <LotteryPrizeEditor v-model="form.prizes" :minimum-prizes="hasEntries ? activity?.spec.prizes : undefined" :disabled="busy" />

      <LotteryAudienceEditor v-model:conditions="form.conditions" v-model:match="form.match" v-model:date="form.business_date"
        :date-locked="hasEntries" :disabled="busy">
        <template #preview>
          <div class="lottery-preview-row">
            <AntButton type="text" :loading="previewBusy" :disabled="busy" @click="check">
              <template #icon><TeamOutlined aria-hidden="true" /></template>核对符合人数
            </AntButton>
            <span v-if="preview" role="status">符合条件 <strong>{{ preview.eligible_count.toLocaleString() }}</strong> 人</span>
          </div>
        </template>
      </LotteryAudienceEditor>
    </form>
    <template #footer>
      <div class="lottery-footer-content">
        <AntAlert v-if="validationError || error" type="error" show-icon :message="validationError || error" />
        <div class="lottery-footer-actions">
          <AntButton :disabled="busy" @click="close">关闭</AntButton>
          <AntButton :type="live ? 'primary' : 'default'" :loading="busy" :disabled="previewBusy || !!confirming" @click="saveDraft">
            <template #icon><SaveOutlined aria-hidden="true" /></template>{{ live ? '保存修改' : '保存草稿' }}
          </AntButton>
          <AntButton v-if="!live" type="primary" :loading="previewBusy" :disabled="busy || !!confirming" @click="reviewPublish">
            <template #icon><RocketOutlined aria-hidden="true" /></template>核对并发布
          </AntButton>
        </div>
      </div>
    </template>
    <AntModal :open="!!confirming" :title="confirming === 'publish' ? '确认发布抽奖' : '确认更新抽奖'"
      :mask-closable="false" :z-index="1100" :ok-text="confirming === 'publish' ? '确认发布' : '确认保存'" cancel-text="返回编辑"
      @ok="confirm" @cancel="confirming = null">
      <template v-if="confirming === 'publish' && preview">
        <p class="lottery-publish-name">{{ form.title.trim() }}</p>
        <dl class="reward-facts lottery-publish-facts">
          <div><dt>符合条件</dt><dd>{{ preview.eligible_count.toLocaleString() }} 人</dd></div>
          <div><dt>中奖名额</dt><dd>{{ preview.prize_count.toLocaleString() }} 位</dd></div>
          <div><dt>总奖额</dt><dd><small>$</small>{{ lotteryMoney(preview.prize_total) }}</dd></div>
        </dl>
        <AntAlert v-if="preview.eligible_count < preview.prize_count" type="warning" show-icon message="当前符合条件的人数少于设置的中奖名额。" />
        <p class="reward-note lottery-publish-note"><CheckCircleOutlined aria-hidden="true" /> 发布后将按所设时间开放报名。</p>
      </template>
      <p v-else>保存后，本场将按新规则运行。已报名用户的参与资格和原奖项不会减少。</p>
    </AntModal>
  </BusinessDrawer>
</template>
