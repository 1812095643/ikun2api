<script setup lang="ts">
import UserEditModal from './UserEditModal.vue'
defineProps<{ show: boolean }>()
defineEmits<{ close: []; success: [] }>()
</script>
<template>
  <UserEditModal :show="show" :user="null" create @close="$emit('close')" @success="$emit('success')" />
</template>
