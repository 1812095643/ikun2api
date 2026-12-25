<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import sprite from '@/assets/icons/chat-work.svg?url'
import { Marked } from 'marked'
import DOMPurify from 'dompurify'
import { useClipboard } from '@/composables/useClipboard'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import '@/styles/chat-answer.css'
const props = defineProps<{ text: string; writing: boolean; disableLinks?: boolean }>()
const { tr } = useChatText(), { copyToClipboard } = useClipboard()
const root = ref<HTMLElement>()
const escape = (value: string) => value.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;')
const markdown = new Marked({ breaks: true, gfm: true, renderer: {
  html: ({text}) => escape(text), image: ({text}) => escape(text),
  link({href, tokens}) {
    const label = this.parser.parseInline(tokens)
    return !props.disableLinks && /^https?:\/\//i.test(href) ? `<a href="${escape(href)}" rel="noreferrer noopener">${label}</a>` : label
  },
}})
const html = computed(() => DOMPurify.sanitize(markdown.parse(props.text, { async:false }), {
  ALLOWED_TAGS: ['p','br','hr','blockquote','h1','h2','h3','h4','h5','h6','ul','ol','li','strong','em','s','del','pre','code','table','thead','tr','td','th','tbody','a'],
  ALLOWED_ATTR: ['href','rel','class','start'], ALLOWED_URI_REGEXP:/^https?:\/\//i, ALLOW_DATA_ATTR:false
}))
let revision = 0
watch([root, html, () => props.writing], async () => {
  const v = ++revision, el = root.value
  if (!el || props.writing) return
  const blocks = el.querySelectorAll('pre > code')
  if (blocks.length) {
    const { default: hljs } = await import('highlight.js/lib/common')
    if (v !== revision) return
    for (const code of Array.from(blocks)) {
      const text = code.textContent || '', lang = code.className.replace(/^language-/,'')
      if (lang && hljs.getLanguage(lang) && text.length < 100000) code.innerHTML = hljs.highlight(text,{language: lang, ignoreIllegals: true}).value
      const header = document.createElement('div')
      header.className = 'chat-code-head'
      const language = document.createElement('span')
      language.textContent = lang || tr('代码','Code')
      const button = document.createElement('button')
      const icon = document.createElementNS('http://www.w3.org/2000/svg','svg')
      const use = document.createElementNS(icon.namespaceURI,'use')
      use.setAttribute('href', `${sprite}#Copy`)
      icon.setAttribute('aria-hidden','true')
      icon.append(use)
      button.type = 'button'
      button.title = tr('复制代码','Copy code')
      button.append(icon, button.title)
      button.onclick = async () => {
        if (!await copyToClipboard(text)) return
        use.setAttribute('href',`${sprite}#CheckMd`)
        setTimeout(() => use.setAttribute('href',`${sprite}#Copy`),1600)
      }
      header.append(language, button)
      code.parentElement?.prepend(header)
    }
  }
  if (/\$|\\[([]/.test(props.text)) {
    const [{ default: renderMath }] = await Promise.all([import('katex/contrib/auto-render'), import('katex/dist/katex.min.css')])
    if (v !== revision) return
    renderMath(el,{ trust:false, throwOnError:false, maxExpand:500, maxSize:20, strict:'ignore', errorCallback: () => {}, delimiters:[
      {left:'$$',right:'$$',display:true},{left:'\\[',right:'\\]',display:true},{left:'\\(',right:'\\)',display:false},{left:'$',right:'$',display:false}
    ] })
  }
}, { flush: 'post' })
onBeforeUnmount(() => { revision++ })
function click(event: MouseEvent) {
  const link = (event.target as HTMLElement).closest('a')
  if (!link) return
  event.preventDefault()
  if (confirm(tr('即将打开外部链接','Open external link?') + '\n' + link.href)) window.open(link.href,'_blank','noopener,noreferrer')
}
defineExpose({ plain: () => {
  const copy = root.value?.cloneNode(true) as HTMLElement | undefined
  copy?.querySelectorAll('.chat-code-head, .katex-html').forEach(node => node.remove())
  return copy?.textContent || props.text
} })
</script>
<template><div ref="root" class="chat-answer" @click="click" v-html="html"/></template>
