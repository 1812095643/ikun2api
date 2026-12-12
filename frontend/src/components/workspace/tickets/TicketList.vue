<script setup lang="ts">
import { DeleteOutlined, MessageOutlined, NotificationOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntList from 'ant-design-vue/es/list'
import AntPagination from 'ant-design-vue/es/pagination'
import AntTag from 'ant-design-vue/es/tag'
import AntSpin from 'ant-design-vue/es/spin'
import type { TicketPage, TicketStatus } from '@/api/workspace'
import { formatTime } from '@/api/workspace'

defineProps<{ result: TicketPage | null; selected: number; loading: boolean; admin: boolean; busy: boolean }>()
const emit = defineEmits<{ select: [id: number]; page: [page: number]; remove: [ticket: TicketPage['items'][number]] }>()
const labels: Record<TicketStatus, string> = {
  open: '待处理', in_progress: '处理中', waiting_user: '待回复', resolved: '已解决', closed: '已关闭'
}
const colors: Record<TicketStatus, string> = {
  open: 'processing', in_progress: 'processing', waiting_user: 'warning', resolved: 'success', closed: 'default'
}
</script>

<template>
  <div class="ikun-ticket-list">
    <AntSpin :spinning="loading">
      <AntList v-if="result?.items.length" :data-source="result.items" row-key="id" :split="false" class="ikun-ticket-list-items">
        <template #renderItem="{ item: ticket }">
          <AntList.Item :class="{ 'is-active': selected === ticket.id }">
            <template #actions>
              <AntButton v-if="admin" type="text" size="small" danger :disabled="busy" :aria-label="'删除工单 #' + ticket.id"
                @click="emit('remove', ticket)">
                <template #icon><DeleteOutlined /></template>
              </AntButton>
            </template>
            <button class="ikun-ticket-row" type="button" :aria-pressed="selected === ticket.id" @click="emit('select', ticket.id)">
              <span class="ikun-ticket-row-icon" aria-hidden="true">
                <NotificationOutlined v-if="ticket.origin === 'admin'" /><MessageOutlined v-else />
              </span>
              <span class="ikun-ticket-row-main">
                <span class="ikun-ticket-row-title">
                  <strong :title="'#' + ticket.id + ' ' + ticket.subject">
                    <span class="ikun-ticket-row-id">#{{ ticket.id }}</span> {{ ticket.subject }}
                    <span v-if="ticket.origin === 'admin'" class="ikun-ticket-origin"> · 管理员通知</span>
                  </strong>
                  <time :datetime="ticket.updated_at">{{ formatTime(ticket.updated_at) }}</time>
                  <AntTag v-if="ticket.unread_count" color="processing" class="ikun-ticket-unread"
                    :aria-label="ticket.unread_count + ' 条未读'">
                    {{ ticket.unread_count > 99 ? '99+' : ticket.unread_count }}
                  </AntTag>
                </span>
                <span class="ikun-ticket-row-bottom">
                  <AntTag :color="colors[ticket.status as TicketStatus]">{{ labels[ticket.status as TicketStatus] }}</AntTag>
                  <span v-if="admin" class="ikun-ticket-row-user" :title="ticket.user_email">{{ ticket.user_email }}</span>
                  <span v-else-if="ticket.queue_position && !(ticket.origin === 'admin' && ticket.status === 'waiting_user')" class="ikun-ticket-queue">
                    排队第 {{ ticket.queue_position }} 位
                  </span>
                  <AntTag v-if="ticket.priority === 'urgent'" color="error">紧急</AntTag>
                </span>
              </span>
            </button>
          </AntList.Item>
        </template>
      </AntList>
      <AntEmpty v-else-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" class="ikun-ticket-list-empty">
        <template #description>{{ admin ? '目前没有匹配的工单' : '还没有工单，需要帮助时可直接创建一张' }}</template>
      </AntEmpty>
      <div v-else class="ikun-ticket-list-loading" />
    </AntSpin>
    <footer v-if="result && result.total > result.page_size" class="ikun-ticket-list-footer">
      <span>共 {{ result.total }} 张</span>
      <AntPagination size="small" :current="result.page" :page-size="result.page_size" :total="result.total"
        :show-size-changer="false" :show-less-items="true" @change="emit('page', $event)" />
    </footer>
  </div>
</template>

<style scoped>
.ikun-ticket-list { display: flex; min-width: 0; min-height: 0; flex: 1; flex-direction: column; overflow: hidden; }
.ikun-ticket-list :deep(.ant-spin-nested-loading), .ikun-ticket-list :deep(.ant-spin-container) { min-height: 0; flex: 1; }
.ikun-ticket-list :deep(.ant-spin-container) { display: flex; flex-direction: column; }
.ikun-ticket-list-items { flex: 1; overflow: auto; overscroll-behavior: contain; }
.ikun-ticket-list-items :deep(.ant-list-items) { display: grid; gap: 7px; padding: 10px; }
.ikun-ticket-list-items :deep(.ant-list-item) {
  align-items: stretch;
  gap: 0;
  padding: 0;
  border: 1px solid var(--ikun-line);
  border-radius: var(--ikun-radius);
  background: var(--ikun-panel);
  transition: border-color var(--ikun-color-duration), background-color var(--ikun-color-duration);
}
.ikun-ticket-list-items :deep(.ant-list-item:hover) { border-color: color-mix(in srgb, var(--ikun-accent) 30%, var(--ikun-line)); }
.ikun-ticket-list-items :deep(.ant-list-item.is-active) {
  border-color: color-mix(in srgb, var(--ikun-accent) 30%, var(--ikun-line));
  background: color-mix(in srgb, var(--ikun-accent) 6%, var(--ikun-panel));
}
.ikun-ticket-list-items :deep(.ant-list-item-action) { align-self: center; margin-inline: 0 5px; }
.ikun-ticket-list-items :deep(.ant-list-item-action > li) { padding-inline: 0; }
.ikun-ticket-row { display: grid; grid-template-columns: auto minmax(0, 1fr); flex: 1; min-width: 0; align-items: center; gap: 9px; padding: 10px; border-radius: inherit; background: transparent; color: inherit; text-align: start; cursor: pointer; }
.ikun-ticket-row:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 1px; }
.ikun-ticket-row-icon { display: grid; width: 29px; height: 29px; place-items: center; border-radius: 6px; background: var(--ikun-nav-hover); color: var(--ikun-muted); font-size: 15px; }
.ikun-ticket-row-icon :deep(.anticon) { display: flex; align-items: center; line-height: 1; }
.ikun-ticket-row-icon :deep(.anticon svg) { display: block; }
.is-active .ikun-ticket-row-icon { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 10%, var(--ikun-panel)); }
.ikun-ticket-row-main { display: grid; min-width: 0; gap: 4px; }
.ikun-ticket-row-bottom, .ikun-ticket-row-title { display: flex; min-width: 0; align-items: center; gap: 8px; }
.ikun-ticket-row-title strong { min-width: 0; flex: 1; overflow: hidden; font-size: 13px; font-weight: 500; line-height: 1.5; text-overflow: ellipsis; white-space: nowrap; }
.ikun-ticket-row-title time { flex: none; color: var(--ikun-muted); font-size: 10px; font-variant-numeric: tabular-nums; white-space: nowrap; }
.ikun-ticket-row-id { font-variant-numeric: tabular-nums; }
.ikun-ticket-origin { color: var(--ikun-accent); font-size: 11px; }
.ikun-ticket-row-title :deep(.ant-tag), .ikun-ticket-row-bottom :deep(.ant-tag) { margin-inline-end: 0; }
.ikun-ticket-row-bottom :deep(.ant-tag) { font-size: 11px; line-height: 18px; }
.ikun-ticket-unread { min-width: 21px; border-radius: 10px; text-align: center; }
.ikun-ticket-row-bottom { gap: 7px; }
.ikun-ticket-row-user, .ikun-ticket-queue { min-width: 0; flex: 1; overflow: hidden; color: var(--ikun-muted); font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.ikun-ticket-row-bottom :deep(.ant-tag-error) { margin-inline-start: auto; }
.ikun-ticket-list-empty { flex: 1; padding-block: 40px; }
.ikun-ticket-list-empty :deep(.ant-empty-description) { color: var(--ikun-muted); font-size: 12px; }
.ikun-ticket-list-loading { min-height: 200px; }
.ikun-ticket-list-footer { display: flex; min-height: 48px; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 12px; border-block-start: 1px solid var(--ikun-line); color: var(--ikun-muted); font-size: 12px; }
.ikun-ticket-list-footer :deep(.ant-pagination) { margin: 0; }
@media (max-width: 900px) {
  .ikun-ticket-list-footer { position: sticky; inset-block-end: 0; background: var(--ikun-panel); }
}
</style>
