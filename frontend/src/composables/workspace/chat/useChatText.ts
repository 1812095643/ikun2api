import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChatOffer, Funding } from '@/api/chat'
import { modelOfferSummary } from '@/components/workspace/models/modelOfferPricing'

export function useChatText() {
  const { locale } = useI18n()
  const zh = computed(() => locale.value.startsWith('zh'))
  const tr = (cn: string, en: string) => zh.value ? cn : en
  const notices = computed<Record<string, string>>(() => ({
    FILE_SIZE: tr('请选择不超过 10 MB 的文件，PDF 最多 100 页，文本最多 30 万字。', 'Choose files under 10 MB, 100 PDF pages or 300,000 characters.'),
    FILE: tr('无法读取这个文件，请换用文本、PDF 或图片。', 'Use a readable text file, PDF or image.'),
    EMPTY_FILE: tr('没有提取到文字，扫描件请改发截图。', 'No text found. Send a screenshot of the scanned page instead.'),
    TOO_LARGE: tr('当前问题或附件超出容量，请缩短内容或减少附件。', 'Shorten your question or remove an attachment.'),
    IMAGES: tr('此模型不支持图片，请换用支持识图的模型或移除图片。', 'Choose a vision model or remove the images.'),
    IMPORT: tr('备份内容不完整或格式不受支持，原有数据已保留。', 'Invalid backup. Your existing data is unchanged.'),
    AUTH: tr('登录已过期，请重新登录后再发送。', 'Sign in again before sending.'),
    OFFER: tr('模型、分组或价格已更新，请重新选择后发送。', 'Model access or pricing changed. Select a new offer before sending.'),
    BUSY: tr('当前账号还有回答在生成，请稍后再试。', 'Another answer is being generated on this account.'),
    DUPLICATE: tr('本次请求已受理，请在使用记录中核对。', 'Already submitted. Check your usage.'),
    RATE: tr('发送过于频繁，请稍后再试。', 'Too many requests. Try again shortly.'),
    INPUT: tr('请检查上下文长度、生成参数及附件。', 'Check message length, parameters and attachments.'),
    FUNDS: tr('请检查当前余额、订阅额度和使用权限，或手动切换计费来源。', 'Check your balance, plan and access, or choose another funding source.'),
    UNAVAILABLE: tr('暂时无法连接模型，请稍后刷新。', 'Model temporarily unavailable. Refresh to try again.'),
    INTERRUPTED: tr('连接已中断，请先核对使用记录再重试。', 'Connection interrupted. Check usage before retrying.'),
    CONFLICT: tr('这段对话已在其他页面更新。已保留当前草稿，请重新打开最新版本。', 'This chat changed in another tab. Your draft was kept. Reopen the latest version.'),
    MEMORY: tr('本次内容仅在当前页面可用，请先导出。', 'This session is only in memory. Export it before leaving.'),
    MISSING: tr('这段对话保存在创建它的浏览器中，可新建或导入备份。', 'Chat not found in this browser. Start a new chat or import a backup.'),
    COUNT: tr('每次最多添加 5 个附件。', 'Attach up to five files per message.'),
    PARAMS: tr('已移除新模型不支持的参数。', 'Unsupported settings have been cleared.'),
    CHOOSE: tr('请选择可用的模型与分组。', 'Choose a model and group.'),
  }))
  const rateLabel = (rate: number) => `${Number(rate.toPrecision(10))}×`
  const fundingLabel = (source: Funding) => source === 'balance' ? tr('余额','Balance') : tr('通用订阅','Subscription')
  function offerPrice(o: ChatOffer) {
    const summary = modelOfferSummary({ ...o.group, user_rate_multiplier: o.rate }, o.model)
    const price = 'unit' in summary
      ? `${summary.unit}${tr(' / 次',' / call')}`
      : `${tr('输入','In')} ${summary.input} · ${tr('输出','Out')} ${summary.output} / 1M`
    return price + (summary.hasLevels ? tr(' 起',' +') : '')
  }
  return { tr, notices, zh, rateLabel, fundingLabel, offerPrice }
}
