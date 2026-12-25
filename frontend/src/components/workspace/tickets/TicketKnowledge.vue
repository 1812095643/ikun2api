<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Alert, Button, Checkbox, Empty, Input, Popconfirm, Select, Spin, Tag, Textarea } from 'ant-design-vue'
import { ArrowLeftOutlined, CheckOutlined, PlusOutlined, SaveOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { assistant, type SupportKnowledge } from '@/api/admin/assistant'
import { useAppStore } from '@/stores/app'

const app = useAppStore()
const items = ref<SupportKnowledge[]>([])
const busy = ref(false)
const problem = ref('')
const query = ref('')
const filter = ref('all')
const mode = ref<'list' | 'edit' | 'review'>('list')
const editing = ref<SupportKnowledge>()
const article = reactive({ title: '', keywords: '', content: '' })
const allowAuto = ref(false)
const choices = computed(() => [
  { label: '全部 · ' + items.value.length, value: 'all' },
  { label: '草稿 · ' + items.value.filter(item => item.status === 'draft').length, value: 'draft' },
  { label: '已发布 · ' + items.value.filter(item => item.status === 'published').length, value: 'published' },
  { label: '可自动答复 · ' + items.value.filter(item => item.auto_reply_allowed).length, value: 'auto' }
])
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return items.value.filter(item => (filter.value === 'all' || filter.value === item.status ||
    (filter.value === 'auto' && item.auto_reply_allowed)) &&
    [item.title, item.keywords, item.content].some(s => s.toLowerCase().includes(term)))
})

async function load() {
  busy.value = true
  problem.value = ''
  try { items.value = (await assistant.supportKnowledge()).items }
  catch (e) { problem.value = (e as Error).message || '请重新读取知识库。' }
  finally { busy.value = false }
}
onMounted(load)

function open(next: typeof mode.value, entry?: SupportKnowledge) {
  problem.value = ''
  editing.value = entry
  article.title = entry?.title ?? ''
  article.keywords = entry?.keywords ?? ''
  article.content = entry?.content ?? ''
  allowAuto.value = false
  mode.value = next
}
async function change(action: 'save' | 'publish' | 'retract' | 'remove', item = editing.value) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    if (action === 'save') {
      if (item) await assistant.updateSupportKnowledge(item.id, { ...article, revision: item.revision })
      else await assistant.createSupportKnowledge({ ...article })
    } else if (item) {
      if (action === 'publish') await assistant.publishSupportKnowledge(item.id, item.revision, allowAuto.value)
      if (action === 'retract') await assistant.retractSupportKnowledge(item.id, item.revision)
      if (action === 'remove') await assistant.deleteSupportKnowledge(item.id, item.revision)
    }
    app.showSuccess({ save: '已保存为草稿', publish: '知识已发布', retract: '已撤回为草稿', remove: '已删除草稿' }[action])
    open('list')
    filter.value = 'all'
    query.value = ''
    await load()
  } catch (e) {
    problem.value = (e as Error).message || '请重新读取后核对条目版本。'
  } finally { busy.value = false }
}
</script>

<template>
  <Spin :spinning="busy">
    <div class="knowledge">
      <Alert v-if="problem" show-icon type="warning" :message="problem">
        <template v-if="mode === 'list'" #action><Button size="small" @click="load">重新读取</Button></template>
      </Alert>
      <template v-if="mode === 'list'">
        <div class="filters">
          <Input v-model:value="query" allow-clear placeholder="标题、问法或正文" aria-label="搜索知识">
            <template #prefix><SearchOutlined /></template>
          </Input>
          <Select v-model:value="filter" :options="choices" aria-label="发布状态" />
          <Button type="primary" @click="open('edit')"><template #icon><PlusOutlined /></template>新增知识</Button>
        </div>
        <Empty v-if="!busy && !filtered.length" :image="Empty.PRESENTED_IMAGE_SIMPLE"
          :description="items.length ? '没有匹配的知识' : '还没有知识，先添加一条常见问题吧'">
          <p v-if="!items.length">查价、接入和用量查询已有站内指引。自定义答复审核发布后，两位助理共用。</p>
        </Empty>
        <article v-for="item in filtered" :key="item.id">
          <div class="row">
            <strong>{{ item.title }}</strong>
            <Tag :color="item.auto_reply_allowed ? 'success' : item.status === 'published' ? 'processing' : 'default'">
              {{ item.auto_reply_allowed ? '可自动答复' : item.status === 'published' ? '仅供审稿' : '草稿' }}
            </Tag>
          </div>
          <p>{{ item.content }}</p>
          <div class="row">
            <small>v{{ item.revision }} · {{ item.keywords || '按标题匹配' }}</small>
            <Button type="link" size="small" @click="open('edit', item)">编辑</Button>
            <template v-if="item.status === 'draft'">
              <Popconfirm title="删除这条草稿？" ok-text="删除" cancel-text="取消" @confirm="change('remove', item)">
                <Button danger type="link" size="small">删除</Button>
              </Popconfirm>
              <Button type="link" size="small" @click="open('review', item)">审核发布</Button>
            </template>
            <Popconfirm v-else title="撤回后，引用此版本的未发送草稿将失效。" ok-text="撤回" cancel-text="取消" @confirm="change('retract', item)">
              <Button type="link" size="small">撤回</Button>
            </Popconfirm>
          </div>
        </article>
      </template>
      <template v-else>
        <div class="row">
          <Button type="text" aria-label="返回知识列表" @click="open('list')"><ArrowLeftOutlined /></Button>
          <strong>{{ mode === 'review' ? '审核发布' : editing ? '编辑知识' : '新增知识' }}</strong>
        </div>
        <template v-if="mode === 'edit'">
          <label>标题<Input v-model:value="article.title" :maxlength="160" placeholder="例如：如何查看可用模型？" /></label>
          <label>关键词与常见问法
            <Input v-model:value="article.keywords" :maxlength="512" placeholder="例如：模型价格，怎么收费，费用怎么算" />
          </label>
          <label>对外答复
            <Textarea v-model:value="article.content" show-count :maxlength="3000" :auto-size="{ minRows: 6, maxRows: 12 }"
              placeholder="仅填写可以公开的答复，不包含用户资料或凭据。" />
          </label>
          <Alert v-if="editing?.status === 'published'" show-icon type="warning" message="保存后将撤回旧版本，新内容需要重新审核。" />
        </template>
        <template v-else>
          <div class="preview">
            <strong>{{ article.title }}</strong>
            <p>{{ article.keywords || '仅按标题匹配' }}</p>
            <div>{{ article.content }}</div>
          </div>
          <Checkbox v-model:checked="allowAuto" :disabled="!article.keywords.trim()">允许这条低风险问答自动发送</Checkbox>
          <p>用户不必逐字匹配。坐席可选用这段原文，也可以和其他获准的答复组合发送。未勾选时仅供起草。</p>
        </template>
        <div class="row submit">
          <Button @click="open('list')">取消</Button>
          <Button v-if="mode === 'edit'" type="primary" :disabled="!article.title.trim() || !article.content.trim()" @click="change('save')">
            <template #icon><SaveOutlined /></template>保存草稿
          </Button>
          <Button v-else type="primary" @click="change('publish')"><template #icon><CheckOutlined /></template>确认发布</Button>
        </div>
      </template>
    </div>
  </Spin>
</template>

<style scoped>
.knowledge, label, .preview { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr); gap: 16px; font-size: 13px; }
label { gap: 7px; }
.filters { display: grid; grid-template-columns: minmax(0, 1fr) 136px auto; gap: 8px; }
.knowledge :deep(.ant-empty) { margin: 68px 0; }
.knowledge :deep(.ant-empty-description) { font-size: 14px; }
.row { display: flex; align-items: center; gap: 6px; }
.submit { justify-content: flex-end; margin-top: 8px; }
article { display: grid; grid-template-columns: minmax(0, 1fr); gap: 9px; padding: 0 0 14px; border-bottom: 1px solid var(--ikun-line); }
strong { flex: 1; min-width: 0; font-size: 14px; font-weight: 550; overflow-wrap: anywhere; }
.row :deep(.ant-tag) { margin: 0; }
p, small { margin: 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
article p { display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; font-size: 13px; }
small { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.preview { padding: 16px; gap: 7px; border-radius: var(--ikun-radius); background: var(--ikun-nav-hover); line-height: 1.7; }
.preview div { margin-top: 8px; white-space: pre-wrap; overflow-wrap: anywhere; }
@media (max-width: 520px) {
  .filters { grid-template-columns: minmax(0, 1fr) auto; }
  .filters > :first-child { grid-column: 1 / -1; }
  article .row { flex-wrap: wrap; }
}
</style>
