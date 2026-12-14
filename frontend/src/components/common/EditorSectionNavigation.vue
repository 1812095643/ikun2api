<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useEventListener } from "@vueuse/core";
import { useI18n } from "vue-i18n";

const props = defineProps<{ formId: string; sections: readonly string[]; namespace: string }>();
const { t } = useI18n();
const active = ref(props.sections[0]);
const nav = ref<HTMLElement | null>(null);
const viewport = ref<HTMLElement | null>(null);
let destination: { section: string; top: number } | undefined;
const sectionHeading = (section: string) => document.getElementById(`${props.formId}-${section}`);

const updateActiveSection = () => {
  const body = viewport.value;
  if (!nav.value || !body) return;
  // 页面末尾可能没有足够空间滚动到标题，保留管理员明确选择的区段。
  if (destination && Math.abs(body.scrollTop - destination.top) <= 1) {
    active.value = destination.section;
    return;
  }
  const readingLine = nav.value.getBoundingClientRect().bottom + 20;
  let current = props.sections[0];
  for (const section of props.sections) {
    const heading = sectionHeading(section);
    if (heading && heading.getBoundingClientRect().top <= readingLine) current = section;
  }
  active.value = current;
};

const goToSection = (section: string) => {
  const heading = sectionHeading(section);
  const body = viewport.value;
  if (!heading || !body || !nav.value) return;
  const offset = body.scrollTop + heading.getBoundingClientRect().top - nav.value.getBoundingClientRect().bottom - 12;
  const top = Math.max(0, Math.min(offset, body.scrollHeight - body.clientHeight));
  destination = { section, top };
  active.value = section;
  heading.focus({ preventScroll: true });
  const reduceMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches;
  body.scrollTo({ top, behavior: reduceMotion ? "auto" : "smooth" });
};

onMounted(() => {
  viewport.value = nav.value?.closest<HTMLElement>(".ant-drawer-body") ?? null;
});
useEventListener(viewport, "scroll", updateActiveSection, { passive: true });
useEventListener(viewport, ["wheel", "touchstart", "pointerdown"], () => { destination = undefined; }, { passive: true });
</script>

<template>
  <nav ref="nav" :aria-label="t(`${namespace}.navigation`)">
    <button v-for="section in sections" :key="section" type="button" :aria-controls="`${formId}-${section}`"
      :aria-current="active === section ? 'location' : undefined" @click="goToSection(section)">
      {{ t(`${namespace}.${section}`) }}
    </button>
  </nav>
</template>
