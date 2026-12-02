<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores'
import { teamsAPI } from '@/api/teams'
import type { TeamInvitationPreview } from '@/types/teams'
import { teamErrorText } from '@/utils/teamFormat'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const token = route.hash.slice(1) || sessionStorage.getItem('ikun:pending-team-invite') || ''
if (auth.isAuthenticated) sessionStorage.removeItem('ikun:pending-team-invite')
function rememberInvitation() { if (token) sessionStorage.setItem('ikun:pending-team-invite', token) }
const preview = shallowRef<TeamInvitationPreview>()
const loading = shallowRef(true)
const error = shallowRef('')
const redirectToLogin = computed(() => ({ path: '/login', query: { redirect: '/teams/invite' }, hash: route.hash }))

onMounted(async () => {
  try { preview.value = await teamsAPI.getInvitationPreview(token) }
  catch (e) { error.value = teamErrorText(e, t) }
  finally { loading.value = false }
})
async function accept() {
  if (!preview.value?.valid || loading.value) return
  loading.value = true
  try { const member = await teamsAPI.acceptInvitationByToken(token); await router.replace('/teams/' + member.team_id) }
  catch (e) { error.value = teamErrorText(e, t) }
  finally { loading.value = false }
}
</script>

<template>
  <main class="mx-auto flex min-h-screen max-w-lg items-center px-4">
    <div class="card w-full space-y-4 p-6">
      <h1 class="text-xl font-semibold">{{ t('teams.ui.invitationTitle') }}</h1>
      <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
      <template v-if="preview">
        <h2 class="text-lg">{{ preview.team_name }}</h2>
        <p v-if="preview.team_description" class="text-sm text-gray-500">{{ preview.team_description }}</p>
        <p v-if="!preview.valid && !preview.already_member" class="text-sm text-gray-500">{{ t('teams.ui.inviteUnavailable') }}</p>
        <RouterLink v-if="preview.already_member" :to="'/teams/' + preview.team_id" class="btn btn-primary">{{ t('teams.actions.openWorkspace') }}</RouterLink>
        <button v-else-if="preview.valid && auth.isAuthenticated" type="button" class="btn btn-primary" :disabled="loading" @click="accept">{{ t('teams.invitationsInbox.accept') }}</button>
        <RouterLink v-else-if="preview.valid" :to="redirectToLogin" class="btn btn-primary" @click="rememberInvitation">
          {{ t('teams.ui.loginToJoin') }}
        </RouterLink>
      </template>
      <RouterLink v-if="!loading" :to="auth.isAuthenticated ? '/teams' : '/login'" class="block text-sm text-primary-600">{{ t('common.back') }}</RouterLink>
    </div>
  </main>
</template>
