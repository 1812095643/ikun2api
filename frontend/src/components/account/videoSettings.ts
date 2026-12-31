import type { ChannelVideoRate } from '@/api/admin/channels'
export type VideoRate = ChannelVideoRate & { model: string; price?: number; max_tokens?: number }
export type VideoPolicy = {enabled?: boolean; rates: VideoRate[]}
export const videoProviders = [
  { value:'grok', icon:'grok', label:'Grok', url:'https://api.x.ai/v1', protocol:'xai' },
  { value:'seedance', icon:'doubao', label:'豆包', url:'https://ark.cn-beijing.volces.com/api/v3', protocol:'ark' },
  { value:'muse', icon:'muse', label:'Muse', url:'https://api.meta.ai/v1', protocol:'meta' },
  { value:'minimax', icon:'minimax', label:'MiniMax', url:'https://api.minimax.cn/v1', protocol:'minimax' },
  { value:'custom', icon:'video', label:'通用视频', url:'', protocol:'videos' }
]
export const miniMaxVideoModels = ['MiniMax-H3', 'MiniMax-H3-Highspeed', 'MiniMax-H3-Lite', 'MiniMax-H3-Max']
export const isMiniMaxVideo = (model?: string) => miniMaxVideoModels.some(id => id.toLowerCase() === model?.toLowerCase())
export function videoSizes(model?: string, provider?: string) {
  if (provider === 'seedance' || model?.toLowerCase().includes('seedance')) {
    const id = model?.toLowerCase().replace(/(seedance-2)[.]/,'$1-') || ''
    if (id.includes('seedance-2-6-flash')) return ['480p','720p','1080p']
    if (id.includes('seedance-2-6')) return ['720p','1080p','4k']
    if (/seedance-2-(5-flash|0-(fast|mini))/.test(id)) return ['480p','720p']
    return ['480p','720p','1080p','4k']
  }
  if (provider === 'muse' || model?.startsWith('muse-video-2')) return ['720p']
  if (isMiniMaxVideo(model)) return model?.toLowerCase() === 'minimax-h3' ? ['768p', '2k'] : ['480p', '768p']
  if (provider === 'minimax') return ['480p', '768p', '2k']
  return ['480p', '720p', '1080p']
}
export const videoBrand = (provider?: string) => videoProviders.find(item => item.value === provider)
export function videoForm(extra?: Record<string,unknown>){
  const config = extra?.video as Record<string,unknown> | undefined
  return { connection: {provider:'',protocol:'videos',only:false,max_pending:10,poll_rps:20,max_seconds:60,delivery:'auto',hosts:'',create_path:'',status_path:'',link_path:'',content_path:'',...config}, rates:JSON.parse(JSON.stringify(extra?.video_costs || [])) as VideoRate[] }
}
export function videoExtra(v:ReturnType<typeof videoForm>){
  return v.connection.provider ? {video:v.connection,video_costs:v.rates} : {}
}
export function videoAddress(url:string,protocol:string,path?:string){
  const clean=url.trim().replace(/[/]+$/,'')
  const base=protocol==='ark'?clean.replace(/[/]contents[/]generations[/]tasks$/, ''):clean
  if (protocol === 'minimax') return base.replace(/(?:[/]anthropic(?:[/]v1)?|[/]v[12])$/, '') + '/v2/video_generation'
  const prefix=protocol==='ark'?'/api/v3':'/v1'
  const route=path || prefix+({ark:'/contents/generations/tasks',xai:'/videos/generations',newapi:'/video/generations'}[protocol] ?? '/videos')
  if (!route.startsWith('/v1/') && !route.startsWith('/api/v3/')) return base+route
  if (base.endsWith('/v3') && !base.endsWith('/api/v3') && route.startsWith('/api/v3/')) return base+route.slice(7)
  return base.replace(/(?:[/]api[/]v3|[/]v3|[/]v1)$/,'')+route
}
