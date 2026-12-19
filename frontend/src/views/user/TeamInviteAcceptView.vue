<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { useAuthStore } from '@/stores'
import { teamsAPI } from '@/api/teams'
import type { TeamInvitationPreview } from '@/types/teams'
import { formatTeamDateTime, teamErrorText } from '@/utils/teamFormat'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const savedToken = sessionStorage.getItem('ikun:pending-team-invite') || ''
const token = computed(() => route.hash.slice(1) || savedToken)
if (auth.isAuthenticated) sessionStorage.removeItem('ikun:pending-team-invite')
function rememberInvitation() { if (token.value) sessionStorage.setItem('ikun:pending-team-invite', token.value) }
const preview = shallowRef<TeamInvitationPreview>()
const loading = shallowRef(true)
const previewError = shallowRef<'' | 'unavailable' | 'retry'>('')
const accepting = shallowRef(false)
const acceptError = shallowRef('')
const redirectToLogin = computed(() => ({ path: '/login', query: { redirect: '/teams/invite' }, hash: route.hash }))
const backRoute = computed(() => ({ name: auth.isAuthenticated ? 'Teams' : 'Login' }))
let previewSequence = 0

function isUnavailable(error: unknown) {
  const reason = (error as { reason?: string } | null)?.reason
  return reason === 'TEAM_INVITATION_NOT_FOUND' || reason === 'TEAM_INVITATION_INVALID' || reason === 'TEAM_INVITATION_WRONG_TARGET'
}

async function loadPreview() {
  const sequence = ++previewSequence
  preview.value = undefined
  previewError.value = ''
  acceptError.value = ''
  loading.value = !!token.value
  if (!token.value) return
  try {
    const result = await teamsAPI.getInvitationPreview(token.value)
    if (sequence === previewSequence) preview.value = result
  } catch (e) {
    if (sequence === previewSequence) {
      const status = (e as { status?: number } | null)?.status
      previewError.value = isUnavailable(e) || status === 400 || status === 404 ? 'unavailable' : 'retry'
    }
  } finally {
    if (sequence === previewSequence) loading.value = false
  }
}
watch(token, loadPreview, { immediate: true })
onScopeDispose(() => { previewSequence++ })

async function accept() {
  if (!auth.isAuthenticated || !preview.value?.valid || loading.value || accepting.value) return
  const sequence = previewSequence
  accepting.value = true
  acceptError.value = ''
  try {
    const member = await teamsAPI.acceptInvitationByToken(token.value)
    if (sequence === previewSequence) await router.replace({ name: 'TeamWorkspace', params: { id: member.team_id } })
  } catch (e) {
    if (sequence === previewSequence) acceptError.value = isUnavailable(e) ? t('teams.ui.inviteUnavailable') : teamErrorText(e, t)
  } finally {
    accepting.value = false
  }
}
</script>

<template>
  <main class="invite-page">
    <AntCard class="invite-card">
      <template #title><h1>{{ t('teams.ui.invitationTitle') }}</h1></template>
      <div class="invite-content">
        <div v-if="loading" class="invite-loading" role="status"><AntSpin size="small" />{{ t('common.loading') }}</div>
        <AntAlert v-else-if="!token" type="warning" show-icon :message="t('teams.invitePage.missingToken')" />
        <AntAlert v-else-if="previewError" type="warning" show-icon
          :message="t(previewError === 'unavailable' ? 'teams.ui.inviteUnavailable' : 'teams.invitePage.loadRetry')">
          <template v-if="previewError === 'retry'" #action><AntButton type="link" size="small" @click="loadPreview">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <template v-else-if="preview">
          <div v-if="preview.team_name" class="invite-identity">
            <h2>{{ preview.team_name }}</h2>
            <p v-if="preview.team_description">{{ preview.team_description }}</p>
          </div>
          <dl v-if="preview.valid || preview.already_member" class="invite-facts">
            <div v-if="preview.inviter_name"><dt>{{ t('teams.invitePage.inviterLabel') }}</dt><dd>{{ preview.inviter_name }}</dd></div>
            <div v-if="preview.role"><dt>{{ t('teams.ui.memberRole') }}</dt><dd><AntTag>{{ t('teams.roles.' + preview.role) }}</AntTag></dd></div>
            <div v-if="preview.expires_at"><dt>{{ t('teams.invitePage.expiresLabel') }}</dt><dd><time :datetime="preview.expires_at">{{ formatTeamDateTime(preview.expires_at) }}</time></dd></div>
          </dl>
          <AntAlert v-if="preview.already_member" type="info" show-icon :message="t('teams.invitePage.alreadyMemberTitle')" />
          <AntAlert v-else-if="!preview.valid" type="warning" show-icon :message="t('teams.ui.inviteUnavailable')" />
        </template>
        <AntAlert v-if="acceptError" type="warning" show-icon :message="acceptError" role="alert" />
      </div>
      <div v-if="!loading" class="invite-actions">
        <RouterLink :to="backRoute" custom v-slot="{ href, navigate }">
          <AntButton :href="href" @click="navigate">{{ t('common.back') }}</AntButton>
        </RouterLink>
        <RouterLink v-if="preview?.already_member" :to="{ name: 'TeamWorkspace', params: { id: preview.team_id } }" custom v-slot="{ href, navigate }">
          <AntButton type="primary" :href="href" @click="navigate">{{ t('teams.actions.openWorkspace') }}</AntButton>
        </RouterLink>
        <AntButton v-else-if="preview?.valid && auth.isAuthenticated" type="primary" :loading="accepting" @click="accept">
          {{ t('teams.invitationsInbox.accept') }}
        </AntButton>
        <RouterLink v-else-if="preview?.valid" :to="redirectToLogin" custom v-slot="{ href, navigate }">
          <AntButton type="primary" :href="href" @click="event => { rememberInvitation(); navigate(event) }">{{ t('teams.ui.loginToJoin') }}</AntButton>
        </RouterLink>
      </div>
    </AntCard>
  </main>
</template>

<style scoped>
.invite-page { display: grid; min-height: 100dvh; place-items: center; padding: 18px; color: var(--ikun-text); font-family: var(--ikun-font-ui); }
.invite-card { width: min(100%, 500px); border-color: var(--ikun-line); background: var(--ikun-panel); }
.invite-card h1, .invite-identity h2, .invite-identity p { margin: 0; overflow-wrap: anywhere; }
.invite-card h1 { font-size: 17px; }
.invite-identity h2 { font-size: 20px; color: var(--ikun-text); }
.invite-content, .invite-identity, .invite-facts { display: grid; gap: 12px; }
.invite-identity { gap: 5px; }
.invite-identity p, .invite-facts dt { color: var(--ikun-muted); }
.invite-facts { margin: 0; padding-block-start: 12px; border-block-start: 1px solid var(--ikun-line); }
.invite-facts > div { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 12px; }
.invite-facts dt { min-width: 75px; }
.invite-facts dd { margin: 0; overflow-wrap: anywhere; }
.invite-loading, .invite-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.invite-actions { justify-content: flex-end; margin-block-start: 18px; }
</style>
