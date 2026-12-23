<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircleFilled, CopyOutlined, DesktopOutlined, RocketOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntAlert from 'ant-design-vue/es/alert'
import AntSelect from 'ant-design-vue/es/select'
import AntSteps from 'ant-design-vue/es/steps'
import type { ApiKey } from '@/types'
import type { KeyGuideMethod } from '@/data/keyAgentGuides'
import KeyAgentGuide from '@/components/keys/KeyAgentGuide.vue'
import KeyImportAppIcon from '@/components/keys/KeyImportAppIcon.vue'
import { paperPlane } from '@/utils/paperPlane'
import type { Client } from './profile'
import { providerName } from './delivery'
import { useAssistant } from './useAssistant'
import StartPanel from './StartPanel.vue'
import './assistant.css'

const props = defineProps<{ initial?: Client }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const { stage, client, session, ready, model, launched, busy, error, returning, checkedModel,
  plaintext, copied, hide, init, go, connect, launch, deliver, download } = useAssistant(props.initial)
const clients = { ccswitch: 'CC Switch', magpie: 'Magpie' } as const
const manualClient = ref<string | null>(null)
const manualMethod = ref<KeyGuideMethod>('manual')
const manualKey = computed<ApiKey | null>(() => {
  if (!ready.value) return null
  return {
    ...ready.value.text,
    group: ready.value.group,
    group_id: ready.value.group.id,
    group_ids: [ready.value.group.id],
  }
})
const label = computed(() => clients[client.value])
const colors = ['#ffffff', '#86aeff', '#5283de', '#5189ee', '#ffffff', '#c9dcff', '#355aab', '#355aab']
const steps = computed(() => ['confirm', 'connect', 'image'].map(key => ({ title: t('assistant.' + key) })))
</script>

<template>
  <section class="assistant-flow" :aria-busy="busy">
    <div v-if="!session && busy" role="status">{{ t('common.loading') }}</div>
    <template v-if="session">
      <template v-if="!initial && (stage === 'start' || stage === 'confirm' || stage === 'resume')">
        <div class="assistant-hero">
          <div><h2>{{ t('assistant.heading') }}</h2><p>{{ t('assistant.intro') }}</p></div>
          <svg viewBox="0 0 224 136" fill="none" aria-hidden="true">
            <path d="M0 105Q44 117 68 99C102 72 62 59 55 86C44 129 119 89 147 58" stroke="#78a1ed" stroke-width="1.8" stroke-dasharray="3 6" />
            <path d="M55 33q3 9 9 10-7 1-9 10-2-9-9-10 7-1 9-10" fill="#85b2ff" />
            <path d="M187 89q2 8 8 9-6 1-8 9-2-8-8-9 6-1 8-9" fill="#ffba61" />
            <g transform="translate(100 17) scale(.36) translate(-477 -22)" stroke="#4c81e2" stroke-width="1.4" stroke-linejoin="round">
              <polygon v-for="(facet, i) in paperPlane" :key="i" :points="facet.join(' ')" :fill="colors[i]" />
            </g>
          </svg>
        </div>
        <div class="assistant-tabs">
          <button v-if="returning" :disabled="busy" :aria-pressed="stage === 'resume'" @click="go('resume')">{{ t('assistant.mine') }}</button>
          <button :disabled="busy" :aria-pressed="stage === 'start'" @click="go('start')"><RocketOutlined /> {{ t('assistant.auto') }}</button>
          <button :disabled="busy" :aria-pressed="stage === 'confirm'" @click="go('confirm')"><DesktopOutlined /> {{ t('assistant.manual') }}</button>
        </div>
      </template>
      <AntSteps v-else size="small" :responsive="false" :current="stage === 'image' ? 2 : stage === 'connect' ? 1 : 0" :items="steps" />
      <StartPanel v-if="stage === 'start'" :busy="busy" @download="download" />
      <template v-else-if="stage === 'resume'">
        <h2>{{ t('assistant.resume') }}</h2>
        <p>{{ t('assistant.resumeHelp') }}</p>
        <AntAlert v-if="checkedModel" type="success" show-icon :message="t('assistant.checked', { model: checkedModel })" />
        <div class="assistant-actions">
          <AntButton :loading="busy" @click="connect(true)">{{ t('assistant.check') }}</AntButton>
          <AntButton type="primary" :disabled="busy" @click="go('confirm')">{{ t('assistant.reconnect') }}</AntButton>
          <AntButton :disabled="busy" @click="go('image')">{{ t('assistant.recover') }}</AntButton>
        </div>
      </template>
      <template v-else-if="stage === 'confirm'">
        <template v-if="initial">
          <h2>{{ t('assistant.confirmTitle') }}</h2>
          <p>{{ t('assistant.confirmHelp') }}</p>
        </template>
        <div class="assistant-account"><span>{{ session.user.name }}</span><span>{{ t('assistant.signedIn') }}</span></div>
        <h3>{{ t('assistant.client') }}</h3>
        <div class="assistant-clients">
          <button v-for="(name, id) in clients" :key="id" :disabled="busy" :aria-pressed="client === id" @click="client = id">
            <KeyImportAppIcon :app="id" />{{ name }}<CheckCircleFilled v-if="client === id" />
          </button>
        </div>
        <details>
          <summary>{{ t('assistant.missing') }}</summary>
          <p>{{ t('assistant.install') }}</p>
          <a href="https://github.com/farion1231/cc-switch/releases/latest" target="_blank" rel="noreferrer">{{ t('assistant.getCC') }}</a>
        </details>
        <h3>{{ t('assistant.prepare') }}</h3>
        <dl>
          <div><dt>{{ t('assistant.chat') }}</dt><dd>{{ t('assistant.connect') }}</dd></div>
          <div><dt>{{ t('assistant.art') }}</dt><dd>{{ t('assistant.separate') }}</dd></div>
        </dl>
        <p>{{ t('assistant.consent') }}</p>
        <div class="assistant-actions">
          <AntButton type="primary" size="large" :loading="busy" @click="connect()">{{ t('assistant.continue') }}</AntButton>
        </div>
      </template>
      <template v-else-if="stage === 'connect' && ready">
        <h2><KeyImportAppIcon :app="client" /> {{ t('assistant.connectTitle', { app: label }) }}</h2>
        <p>{{ t('assistant.chatOnly') }}</p>
        <dl>
          <div><dt>{{ t('assistant.provider') }}</dt><dd>{{ providerName(ready) }}</dd></div>
          <div><dt>{{ t('assistant.endpoint') }}</dt><dd>{{ ready.profile.gateway }}/v1</dd></div>
          <div><dt>{{ t('assistant.model') }}</dt><dd>
            <AntSelect v-model:value="model" :disabled="busy" :aria-label="t('assistant.model')"
              :options="ready.models.map(value => ({ label: value, value }))" />
          </dd></div>
        </dl>
        <AntButton size="large" type="primary" :loading="busy" @click="launch">{{ t(launched ? 'assistant.reopen' : 'assistant.import', { app: label }) }}</AntButton>
        <h3>{{ t('assistant.verify') }}</h3>
        <ol class="assistant-instructions">
          <li v-for="n in 3" :key="n">{{ t('assistant.' + client + n) }}</li>
        </ol>
        <div class="assistant-actions">
          <AntButton :disabled="busy" @click="go('confirm')">{{ t('assistant.back') }}</AntButton>
          <AntButton v-if="launched" type="primary" :disabled="busy" @click="go('image')">{{ t('assistant.verified') }}</AntButton>
        </div>
        <details v-if="manualKey" class="assistant-manual-config">
          <summary>{{ t('assistant.moreClients') }}</summary>
          <p>{{ t('assistant.moreClientsHelp') }}</p>
          <KeyAgentGuide
            :api-key="manualKey"
            :base-url="ready.profile.gateway"
            :allow-import="false"
            :initial-model="model"
            v-model:client-id="manualClient"
            v-model:method="manualMethod"
          />
        </details>
      </template>
      <template v-else-if="stage === 'image'">
        <h2>{{ t('assistant.toCodex') }}</h2>
        <p>{{ t('assistant.restart') }}</p>
        <AntAlert type="warning" show-icon :message="t('assistant.warning')" />
        <div class="assistant-actions">
          <AntButton size="large" type="primary" :loading="busy" @click="deliver(false)">
            <template #icon><CopyOutlined /></template>{{ t(copied ? 'assistant.copied' : 'assistant.copyPrompt') }}
          </AntButton>
          <AntButton v-if="!plaintext" :disabled="busy" @click="deliver(true)">{{ t('assistant.allow') }}</AntButton>
          <AntButton v-else @click="hide">{{ t('assistant.hide') }}</AntButton>
        </div>
        <textarea v-if="plaintext" readonly spellcheck="false" autocomplete="off" :aria-label="t('assistant.prompt')" :value="plaintext" @focus="($event.target as HTMLTextAreaElement).select()" />
        <p>{{ t('assistant.test') }}</p>
        <div class="assistant-actions">
          <AntButton v-if="!initial" :disabled="busy" @click="go('resume')">{{ t('assistant.mine') }}</AntButton>
          <AntButton @click="$emit('close')">{{ t('assistant.finish') }}</AntButton>
        </div>
      </template>
    </template>
    <AntAlert v-if="error" role="alert" type="error" show-icon :message="t('assistant.errors.' + error)" />
    <AntButton v-if="!session && !busy" @click="init">{{ t('assistant.retry') }}</AntButton>
  </section>
</template>
