<script setup lang="ts">
import AntCard from 'ant-design-vue/es/card'

defineProps<{ title: string; description?: string }>()
</script>

<template>
  <AntCard class="settings-ant-card" :bordered="false">
    <header class="settings-card-head settings-card-heading">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
        <p v-if="$slots.description || description"><slot name="description">{{ description }}</slot></p>
      </div>
      <div v-if="$slots.actions" class="settings-card-actions"><slot name="actions" /></div>
    </header>
    <div v-if="$slots.default" class="settings-card-body"><slot /></div>
    <footer v-if="$slots.footer" class="settings-card-footer settings-card-actions"><slot name="footer" /></footer>
  </AntCard>
</template>
