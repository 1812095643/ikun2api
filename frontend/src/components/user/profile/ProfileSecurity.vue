<script setup lang="ts">
import ProfileLoginSessions from './ProfileLoginSessions.vue'
import ProfilePasskeyCard from './ProfilePasskeyCard.vue'
import ProfilePasswordForm from './ProfilePasswordForm.vue'
import ProfileTotpCard from './ProfileTotpCard.vue'

defineProps<{
  active: boolean
  passkeyEnabled: boolean
}>()
</script>

<template>
  <div class="profile-security">
    <ProfileLoginSessions :active="active" />
    <div class="profile-security-grid">
      <ProfilePasswordForm class="profile-surface" />
      <div class="profile-security">
        <ProfileTotpCard class="profile-surface" />
        <ProfilePasskeyCard class="profile-surface" :enabled="passkeyEnabled" />
      </div>
    </div>
  </div>
</template>
