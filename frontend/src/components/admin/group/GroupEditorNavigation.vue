<script setup lang="ts">
import EditorSectionNavigation from '@/components/common/EditorSectionNavigation.vue'

defineProps<{ formId: string }>()
</script>

<template>
  <EditorSectionNavigation class="group-editor-navigation" :form-id="formId"
    namespace="admin.groups.editorSections" :sections="['general', 'billing', 'models', 'access']" />
</template>
