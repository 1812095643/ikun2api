<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useChatText } from '@/composables/workspace/chat/useChatText'
const { tr } = useChatText()
const visible = ref(false)
const timer = setTimeout(() => { visible.value = true }, 500)
onBeforeUnmount(() => clearTimeout(timer))
</script>
<template><span v-if="visible" class="chat-wait" role="status">{{ tr('正在生成','Generating') }}<i/><i/><i/></span></template>
