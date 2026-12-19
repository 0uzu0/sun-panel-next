
<script setup lang="ts">
import {computed,onMounted,onUnmounted,reactive,ref} from 'vue'
import type {ComponentPublicInstance} from 'vue'
import {api,appearanceApi,notesApi,systemApi,microAppsApi,trustedSourcesApi,networkRulesApi,adminApi,describeError,isAuthError,ApiError,type TrustedSource,type Dashboard,type Group,type Card,type CardAddress,type CardInput,type CardSize,type MonitorWidget,type MonitorWidgetId,type AppEntry,type QuickNote,type MicroApp,type Appearance,type NetworkRule} from './api'
import AdminSections from './AdminSections.vue'
import AppIcon from './components/AppIcon.vue'
import IconPicker from './components/IconPicker.vue'
import { useI18n } from './i18n'
const dashboard=ref<Dashboard|null>(null),user=ref<{email:string;display_name:string;roles:string[];permissions:string[]}|null>(null)
const publicMode=ref(false),publicData=ref<Awaited<ReturnType<typeof api.publicDashboard>>|null>(null)
const loading=ref(true),busy=ref(false),error=ref(''),systemBusy=ref(false)
const showSystem=ref(false),showMicroLibrary=ref(false),showMicroSettings=ref(false),microSettingsApp=ref<MicroApp|null>(null),apps=ref<AppEntry[]>([]),microApps=ref<MicroApp[]>([]),trustedSources=ref<TrustedSource[]>([]),appsLoading=ref(false)
const microSettings=ref<Record<number,Record<string,any>>>({}),microSettingBusy=ref<number|null>(null)
const now=ref(new Date()),notes=ref<QuickNote[]>([]),noteTitle=ref(''),noteContent=ref(''),notesBusy=ref(false),notesComposerOpen=ref(false),searchText=ref('')
/** 与原版一致：搜索框默认使用 Google，可切换 Baidu/Bing，也可自定义引擎；偏好保存在本机。 */
interface SearchEngineDef{id:string;name:string;short:string;url:string;icon?:string}
const DEFAULT_SEARCH_ENGINES:SearchEngineDef[]=[
  {id:'google',name:'Google',short:'G',url:'https://www.google.com/search?q=%s',icon:'https://www.google.com/favicon.ico'},
  {id:'baidu',name:'Baidu',short:'百',url:'https://www.baidu.com/s?wd=%s',icon:'https://www.baidu.com/favicon.ico'},
  {id:'bing',name:'Bing',short:'B',url:'https://www.bing.com/search?q=%s',icon:'https://www.bing.com/favicon.ico'}
]
function loadSearchEngines():SearchEngineDef[]{
  try{
    const parsed=JSON.parse(localStorage.getItem('sunpanel.searchEngines')||'null') as unknown
    if(Array.isArray(parsed)){
      const list=parsed.filter((item):item is SearchEngineDef=>{
        if(!item||typeof item!=='object')return false
        const x=item as Record<string,unknown>
        return typeof x.id==='string'&&typeof x.name==='string'&&typeof x.short==='string'&&typeof x.url==='string'&&/^https?:\/\//i.test(x.url)&&x.url.includes('%s')
      })
      if(list.length)return list.map(engine=>({...engine,icon:typeof engine.icon==='string'?engine.icon:DEFAULT_SEARCH_ENGINES.find(x=>x.id===engine.id)?.icon}))
    }
  }catch{/* 损坏的本机配置回退到内置引擎 */}
  return DEFAULT_SEARCH_ENGINES.map(x=>({...x}))
}
const searchEngines=ref<SearchEngineDef[]>(loadSearchEngines())
const savedSearchEngine=localStorage.getItem('sunpanel.searchEngine')
const searchEngine=ref<SearchEngineDef>(searchEngines.value.find(x=>x.id===savedSearchEngine)||searchEngines.value[0])
const searchNewWindow=ref(localStorage.getItem('sunpanel.searchNewWindow')==='1')
const engineDraft=ref({name:'',short:'',url:'',icon:''}),engineError=ref('')
/** 图标加载失败的引擎回退到文字，避免外链 favicon 不可达时留白。 */
const failedEngineIcons=ref<Record<string,boolean>>({})
/** 只接受 http(s) 或同源地址的引擎图标，避免 javascript: 之类的地址进入 img。 */
function engineIconUrl(engine:SearchEngineDef):string{
  const raw=(engine.icon||'').trim()
  if(failedEngineIcons.value[raw])return ''
  if(/^https?:\/\//i.test(raw))return raw
  if(/^\/(?!\/)/.test(raw))return raw
  return ''
}
function markEngineIconFailed(engine:SearchEngineDef){failedEngineIcons.value={...failedEngineIcons.value,[(engine.icon||'').trim()]:true}}
function persistSearchEngines(){
  localStorage.setItem('sunpanel.searchEngines',JSON.stringify(searchEngines.value))
  if(!searchEngines.value.some(x=>x.id===searchEngine.value.id)){searchEngine.value=searchEngines.value[0];localStorage.setItem('sunpanel.searchEngine',searchEngine.value.id)}
}
function addSearchEngine(){
  engineError.value=''
  const name=engineDraft.value.name.trim(),short=engineDraft.value.short.trim(),url=engineDraft.value.url.trim(),icon=engineDraft.value.icon.trim()
  if(!name||!short||!/^https?:\/\//i.test(url)||!url.includes('%s')||(icon&&!/^(https?:\/\/|\/(?!\/))/i.test(icon))){engineError.value=t('apps.searchEngineInvalid');return}
  searchEngines.value.push({id:'custom-'+Date.now().toString(36),name,short,url,icon:icon||undefined})
  engineDraft.value={name:'',short:'',url:'',icon:''}
  persistSearchEngines()
}
function removeSearchEngine(engine:SearchEngineDef){
  if(searchEngines.value.length<=1)return
  searchEngines.value=searchEngines.value.filter(x=>x.id!==engine.id)
  persistSearchEngines()
}
const engineMenu=ref(false),systemSection=ref<'account'|'apps'|'settings'|'users'|'import'>('account')
const systemStatus=ref<Awaited<ReturnType<typeof systemApi.status>>|null>(null),systemStatusError=ref('')
let clockTimer:number|undefined,loadSeq=0,appsSeq=0
const email=ref(''),password=ref(''),bootstrapToken=ref(''),bootstrapName=ref(''),loginMode=ref(false),bootstrapMode=ref(false),showGroup=ref(false),showCard=ref(false),forgotMode=ref(false)
const groupTitle=ref(''),cardTitle=ref(''),cardDescription=ref(''),cardNote=ref(''),cardIcon=ref('↗')
const cardKind=ref<CardInput['kind']>('link'),cardMicroAppId=ref(0)
const cardAddresses=ref<CardAddress[]>([])
const cardSize=ref<CardInput['size']>('1x1'),cardPublic=ref(false),target=ref<number|null>(null),editingCard=ref<number|null>(null)
const draggedCard=ref<number|null>(null),draggedGroup=ref<number|null>(null)
const CARD_SIZES:CardSize[]=['1x1','2x1','1x2','2x2','2x4','full']
const MONITOR_SIZES:CardSize[]=['1x1','2x1','1x2','2x2','full']
const MONITOR_IDS:MonitorWidgetId[]=['cpu','memory','disk']
const draggedMonitor=ref<MonitorWidgetId|null>(null)
function normalizeMonitorLayout(items?:MonitorWidget[]):MonitorWidget[]{
  const saved=new Map((items||[]).map(item=>[item.id,item.size]))
  return MONITOR_IDS.map(id=>{
    const size=saved.get(id)
    return {id,size:MONITOR_SIZES.includes(size as CardSize)?size as CardSize:'1x1'}
  })
}
const monitorLayout=ref<MonitorWidget[]>(normalizeMonitorLayout())
const endpointMode=ref<'auto'|'lan'|'wan'>(localStorage.getItem('sunpanel.endpoint')==='lan'?'lan':localStorage.getItem('sunpanel.endpoint')==='wan'?'wan':'auto')
const privateNetwork=ref(false)
const networkRules=ref<NetworkRule[]>([])
const showRules=ref(false),rulesBusy=ref(false),rulesDraft=ref<Array<{pattern:string;target_scope:string;enabled:boolean}>>([])
const iframePreview=ref<{url:string;title:string}|null>(null)
const contextMenu=ref<{x:number;y:number;card:Card;group:Group}|null>(null)
const toast=ref(''),iconPickerOpen=ref(false)
type ThemeMode='dark'|'light'|'system'
const savedTheme=localStorage.getItem('sunpanel.theme')
const themeMode=ref<ThemeMode>(savedTheme==='light'||savedTheme==='dark'?savedTheme:'system')
const themeMedia=window.matchMedia('(prefers-color-scheme: light)')
const systemPrefersLight=ref(themeMedia.matches)
const theme=computed<'dark'|'light'>(()=>themeMode.value==='system'?(systemPrefersLight.value?'light':'dark'):themeMode.value)
const cardSimpleMode=ref(localStorage.getItem('sunpanel.cardSimpleMode')==='1')
const wallpaper=ref<Appearance>({site_title:'Sun-Panel',site_logo_url:'',show_site_logo:'true',show_site_title:'true',wallpaper_type:'none',wallpaper_url:'',wallpaper_scrim:'70'})
/** 站点标题可在系统设置中自定义，未设置时保持原版默认值。 */
const siteTitle=computed(()=>wallpaper.value.site_title?.trim()||'Sun-Panel')
const siteLogoUrl=computed(()=>imageWallpaperUrl(wallpaper.value.site_logo_url||''))
const showSiteLogo=computed(()=>wallpaper.value.show_site_logo!=='false')
const showSiteTitle=computed(()=>wallpaper.value.show_site_title!=='false')
const showBrand=computed(()=>(showSiteLogo.value&&!!siteLogoUrl.value)||showSiteTitle.value)
/** 内置渐变壁纸：颜色与后端 gradientWallpaperPresets 的键保持一致。 */
const WALLPAPER_GRADIENTS:Record<string,string>={
  aurora:'radial-gradient(ellipse at 20% 0%, rgba(64,196,190,.22), transparent 55%), radial-gradient(ellipse at 80% 10%, rgba(138,92,255,.20), transparent 55%)',
  sunset:'radial-gradient(ellipse at 15% 5%, rgba(255,122,89,.22), transparent 55%), radial-gradient(ellipse at 85% 0%, rgba(255,196,90,.20), transparent 55%)',
  ocean:'radial-gradient(ellipse at 20% 10%, rgba(47,107,255,.24), transparent 55%), radial-gradient(ellipse at 85% 20%, rgba(0,194,203,.18), transparent 50%)',
  forest:'radial-gradient(ellipse at 18% 0%, rgba(70,180,120,.22), transparent 55%), radial-gradient(ellipse at 82% 15%, rgba(180,200,90,.16), transparent 50%)'
}
/** 壁纸只接受 HTTPS 外链或同源路径，避免混合内容与 CSS 注入。 */
function imageWallpaperUrl(raw:string):string{
  const value=(raw||'').trim()
  if(/^https:\/\//i.test(value))return value
  if(/^\/(?!\/)/.test(value)){const resolved=safeUrl(value);return resolved&&resolved.startsWith(window.location.origin)?resolved:''}
  return ''
}
function applyWallpaper(){
  const root=document.documentElement
  const type=wallpaper.value.wallpaper_type
  const image=type==='image'?imageWallpaperUrl(wallpaper.value.wallpaper_url):''
  if(image){
    // 遮罩随主题取深/浅底色，保证文字对比度并避免浅色主题被压暗。
    const parsed=Number(wallpaper.value.wallpaper_scrim)
    const scrim=(Number.isFinite(parsed)?Math.min(80,Math.max(0,parsed)):70)/100
    const base=theme.value==='light'?'244,246,251':'6,10,18'
    const bg=`linear-gradient(rgba(${base},${scrim}), rgba(${base},${scrim})), url("${image.replace(/"/g,'%22')}") center / cover no-repeat fixed`
    root.style.setProperty('--bg-shell',bg)
    root.style.setProperty('--home-bg',bg)
    return
  }
  const preset=WALLPAPER_GRADIENTS[wallpaper.value.wallpaper_url]
  if(type==='gradient'&&preset){
    root.style.setProperty('--bg-shell',preset+', var(--bg)')
    root.style.setProperty('--home-bg',preset+', var(--home-base)')
    return
  }
  root.style.removeProperty('--bg-shell')
  root.style.removeProperty('--home-bg')
}
function applyTheme(){document.documentElement.dataset.theme=theme.value;localStorage.setItem('sunpanel.theme',themeMode.value);applyWallpaper()}
function setThemeMode(mode:ThemeMode){themeMode.value=mode;applyTheme()}
function onThemeMediaChange(event:MediaQueryListEvent){systemPrefersLight.value=event.matches;if(themeMode.value==='system')applyTheme()}
function setCardSimpleMode(on:boolean){cardSimpleMode.value=on;localStorage.setItem('sunpanel.cardSimpleMode',on?'1':'0')}
function onCardSimpleChange(event:Event){setCardSimpleMode((event.target as HTMLInputElement).checked)}
async function loadAppearance(){try{const data=await appearanceApi.get();if(!data)return;wallpaper.value={site_title:data.site_title||'Sun-Panel',site_logo_url:data.site_logo_url||'',show_site_logo:data.show_site_logo||'true',show_site_title:data.show_site_title||'true',wallpaper_type:data.wallpaper_type||'none',wallpaper_url:data.wallpaper_url||'',wallpaper_scrim:data.wallpaper_scrim||'70'};document.title=siteTitle.value;applyWallpaper()}catch{/* 外观设置加载失败时保留默认背景 */}}
const {lang,t,setLang}=useI18n()
/** 日期/时间格式跟随界面语言；中文仍为 zh-CN，显示与之前完全一致。 */
const locale=computed(()=>lang.value==='zh'?'zh-CN':'en-US')
let toastTimer:number|undefined
const greeting=computed(()=>{const h=new Date().getHours();return h<11?t('welcome.morning'):h<14?t('welcome.noon'):h<18?t('welcome.afternoon'):t('welcome.evening')})
/** 桌面头部：时间、日期和星期，对齐原版 Clock 的 24 小时制展示。 */
const clockTime=computed(()=>String(now.value.getHours()).padStart(2,'0')+':'+String(now.value.getMinutes()).padStart(2,'0'))
const clockDate=computed(()=>`${now.value.getMonth()+1}-${now.value.getDate()}`)
const clockWeek=computed(()=>now.value.toLocaleDateString(locale.value,{weekday:'short'}))
const searchEnabled=computed(()=>!publicMode.value&&apps.value.some(x=>x.app.key==='search'&&x.installed&&x.enabled))
const systemMonitorEnabled=computed(()=>!publicMode.value&&apps.value.some(x=>x.app.key==='system-status'&&x.installed&&x.enabled))
const hostMetrics=computed(()=>systemStatus.value?.host_metrics)
const cpuUsage=computed(()=>{const m=hostMetrics.value;if(!m||!m.cpu_count)return 0;const load=m.load_average?.[0]??0;return Math.min(100,Math.round(load/m.cpu_count*100))})
const memoryUsage=computed(()=>{const m=hostMetrics.value;if(!m||!m.memory_total_bytes)return 0;return Math.round((1-m.memory_available_bytes/m.memory_total_bytes)*100)})
const diskUsage=computed(()=>{const m=hostMetrics.value;if(!m||!m.disk_total_bytes)return 0;return Math.round((1-m.disk_available_bytes/m.disk_total_bytes)*100)})
function toGB(bytes:number|undefined){return ((bytes||0)/1024/1024/1024).toFixed(1)}
/** 系统状态卡片由本地布局驱动：顺序/尺寸来自当前用户的 dashboard.monitor_widgets。 */
const monitorWidgets=computed(()=>monitorLayout.value.map(item=>{
  const metrics=hostMetrics.value
  if(item.id==='cpu')return {id:item.id,size:item.size,title:t('status.cpuShort'),value:cpuUsage.value+'%',percent:cpuUsage.value,detail:t('status.cores',{count:metrics?.cpu_count||0})}
  if(item.id==='memory')return {id:item.id,size:item.size,title:t('status.memoryShort'),value:memoryUsage.value+'%',percent:memoryUsage.value,detail:`${toGB((metrics?.memory_total_bytes||0)-(metrics?.memory_available_bytes||0))} / ${toGB(metrics?.memory_total_bytes)} GB`}
  return {id:item.id,size:item.size,title:t('status.diskShort'),value:diskUsage.value+'%',percent:diskUsage.value,detail:`${toGB((metrics?.disk_total_bytes||0)-(metrics?.disk_available_bytes||0))} / ${toGB(metrics?.disk_total_bytes)} GB`}
}))
function cardMatches(c:Card,keyword:string){
  if(!keyword)return true
  const hay=[c.title,c.description||'',c.note||'',resolveCardURL(c),...effectiveAddresses(c).flatMap(a=>[a.label||'',a.url||''])].join(' ').toLowerCase()
  return keyword.toLowerCase().split(/\s+/).filter(Boolean).every(part=>hay.includes(part))
}
/** 公开页没有登录态，按原版逻辑同样支持在首页就地筛选公开分组。 */
const filteredPublicGroups=computed(()=>{
  const groups=publicData.value?.groups||[]
  const keyword=searchText.value.trim().toLowerCase()
  if(!keyword)return groups
  return groups.map(g=>({...g,cards:g.cards.filter(c=>[c.title,c.description||'',c.url].join(' ').toLowerCase().includes(keyword))})).filter(g=>g.cards.length>0)
})
/** 输入关键词时与原版一致：就地过滤卡片和分组，不跳转页面；回车才打开搜索引擎。 */
const visibleGroups=computed(()=>{
  const groups=dashboard.value?.groups||[]
  const keyword=searchText.value.trim().toLowerCase()
  if(!keyword)return groups
  return groups.map(g=>({...g,cards:(g.cards||[]).filter(c=>cardMatches(c,keyword))})).filter(g=>g.cards.length>0)
})
const searchActive=computed(()=>Boolean(searchText.value.trim())&&(searchEnabled.value||publicMode.value))
const notesAppEnabled=computed(()=>apps.value.some(x=>x.app.key==='quick-notes'&&x.installed&&x.enabled))
/** 可添加为首页小部件的微应用：包已启用且当前用户已安装启用。 */
const homeMicroApps=computed(()=>microApps.value.filter(x=>x.enabled&&x.installed&&x.installation_enabled))
const endpointLabel=computed(()=>endpointMode.value==='auto'?t('endpoint.auto'):endpointMode.value==='lan'?t('endpoint.lan'):t('endpoint.wan'))
function openSystem(section:'account'|'apps'|'settings'|'users'|'import'='account'){systemSection.value=section;showSystem.value=true;engineMenu.value=false;void loadApps();void loadAdminMicroApps()}
function openMicroLibrary(){showMicroLibrary.value=true;void loadApps()}
function openMicroSettings(item:MicroApp){microSettingsApp.value=item;showMicroSettings.value=true}
function openMicroSettingsForCard(c:Card){const app=microCardApp(c);if(app)openMicroSettings(app)}
/** 微应用卡片对应的应用条目；应用被卸载或下架后返回 undefined。 */
function microCardApp(c:Card):MicroApp|undefined{return microApps.value.find(x=>x.id===c.micro_app_id)}
function microCardAppById(id:number):string{return microApps.value.find(x=>x.id===id)?.name||t('micro.cardMissing')}
function microCardReady(c:Card):boolean{const app=microCardApp(c);return !!app&&app.enabled&&app.installed&&app.installation_enabled}
function microCardHint(c:Card):string{return microCardApp(c)?t('micro.cardDisabled'):t('micro.cardMissing')}
function microCardGlyph(c:Card):string{const icon=(c.icon||'').trim();return icon&&icon!=='↗'&&icon.length<=4?icon:''}
function microCardURL(c:Card):string{return '/api/v1/micro-apps/'+(c.micro_app_id||0)+'/content/'}
function onMicroCardLoad(c:Card){const app=microCardApp(c);if(app)postMicroInit(app)}
function microAppOnDashboard(item:MicroApp):boolean{return Boolean(dashboard.value?.groups?.some(g=>(g.cards||[]).some(c=>c.kind==='micro_app'&&c.micro_app_id===item.id)))}
function selectEngine(engine:SearchEngineDef){searchEngine.value=engine;localStorage.setItem('sunpanel.searchEngine',engine.id);engineMenu.value=false}
function saveSearchNewWindow(){localStorage.setItem('sunpanel.searchNewWindow',searchNewWindow.value?'1':'0')}
function cycleEndpoint(){setEndpointMode(endpointMode.value==='auto'?'lan':endpointMode.value==='lan'?'wan':'auto')}
function goLogin(){window.location.href='/'}
function fail(e:unknown){error.value=describeError(e);if(isAuthError(e)){const hadSession=user.value!==null;user.value=null;dashboard.value=null;showSystem.value=false;if(hadSession){bootstrapMode.value=false;loginMode.value=true}}}
function safeUrl(raw:string):string{const value=(raw||'').trim();if(!value)return '';try{const parsed=new URL(value,window.location.origin);return parsed.protocol==='http:'||parsed.protocol==='https:'?value:''}catch{return ''}}
/** RFC1918 / 回环 / 链路本地地址说明访客就在内网，可优先使用内网地址。 */
function isPrivateHost(host:string):boolean{
  if(!host||host==='localhost'||host.endsWith('.local'))return true
  if(/^127\./.test(host)||/^10\./.test(host)||/^192\.168\./.test(host)||/^169\.254\./.test(host))return true
  if(/^172\.(1[6-9]|2\d|3[01])\./.test(host))return true
  return host==='::1'||host==='[::1]'
}
function detectNetwork(){privateNetwork.value=isPrivateHost(window.location.hostname)}
/** 卡片地址：优先使用新接口返回的 addresses，兼容只带旧三列的卡片。 */
function effectiveAddresses(card:Card):CardAddress[]{
  if(card.addresses&&card.addresses.length)return card.addresses
  const list:CardAddress[]=[]
  if(card.url)list.push({label:'',scope:'default',url:card.url})
  if(card.url_lan)list.push({label:'',scope:'lan',url:card.url_lan})
  if(card.url_wan)list.push({label:'',scope:'wan',url:card.url_wan})
  return list
}
function scopeLabel(scope:string):string{
  if(scope==='default')return t('scope.default')
  if(scope==='lan')return t('scope.lan')
  if(scope==='wan')return t('scope.wan')
  return scope
}
/** 规则里的 * 通配符匹配访问域名；精确模式也走同一条路径。 */
function hostMatches(pattern:string,host:string):boolean{
  const value=(pattern||'').trim().toLowerCase()
  if(!value||!host)return false
  if(!value.includes('*'))return value===host
  const escaped=value.replace(/[.+?^${}()|[\]\\]/g,'\\$&').replace(/\*/g,'.*')
  try{return new RegExp('^'+escaped+'$').test(host)}catch{return false}
}
function ruleScope():string{
  const host=window.location.hostname.toLowerCase()
  const match=networkRules.value.find(rule=>rule.enabled&&hostMatches(rule.pattern,host))
  return match?String(match.target_scope||'default'):''
}
/** 手动模式优先用户选择；自动模式先看域名规则，再按访客所在网络选择，最后回落到默认地址。 */
function resolveCardURL(card:Card):string{
  const list=effectiveAddresses(card)
  const pick=(scope:string)=>safeUrl(list.find(a=>a.scope===scope)?.url||'')
  const fallback=()=>safeUrl(list.find(a=>a.scope==='default')?.url||'')||safeUrl(list[0]?.url||'')
  if(endpointMode.value==='lan')return pick('lan')||fallback()
  if(endpointMode.value==='wan')return pick('wan')||fallback()
  const scope=ruleScope()||(privateNetwork.value?'lan':'wan')
  return pick(scope)||fallback()||(scope==='lan'?pick('wan'):pick('lan'))
}
function setEndpointMode(mode:'auto'|'lan'|'wan'){endpointMode.value=mode;localStorage.setItem('sunpanel.endpoint',mode)}
function openAddress(url:string,mode:'new'|'here'){
  const safe=safeUrl(url)
  if(!safe)return
  if(mode==='new')window.open(safe,'_blank','noopener,noreferrer')
  else if(mode==='here')window.location.href=safe
  closeContextMenu()
}
function openIframe(card:Card,url:string){
  const safe=safeUrl(url)
  if(!safe)return
  iframePreview.value={url:safe,title:card.title}
  closeContextMenu()
}
function openRules(){
  rulesDraft.value=networkRules.value.map(rule=>({pattern:rule.pattern,target_scope:rule.target_scope,enabled:rule.enabled}))
  showRules.value=true
}
function addRuleRow(){rulesDraft.value.push({pattern:'',target_scope:'default',enabled:true})}
function removeRuleRow(index:number){rulesDraft.value.splice(index,1)}
async function saveRules(){
  if(rulesBusy.value)return
  rulesBusy.value=true;error.value=''
  try{
    const saved=await networkRulesApi.save(rulesDraft.value.map(rule=>({pattern:rule.pattern.trim(),target_scope:rule.target_scope.trim().toLowerCase(),enabled:rule.enabled})))
    networkRules.value=saved||[]
    showRules.value=false
    showToast(t('toast.rulesSaved'))
  }catch(e){fail(e)}finally{rulesBusy.value=false}
}
const isAdmin=computed(()=>!!user.value?.permissions?.includes('system.admin'))
/** 系统管理面板的分区：account/apps 由 App.vue 自身渲染，其余交给 AdminSections。 */
const adminSection=computed<'settings'|'users'|'import'>(()=>systemSection.value==='users'?'users':systemSection.value==='import'?'import':'settings')
/** 修改当前账户密码：新密码至少 12 位，修改成功后其他登录会话会被撤销。 */
const passwordDraft=ref({current:'',next:'',confirm:''}),passwordBusy=ref(false),passwordError=ref(''),passwordNotice=ref('')
async function changeOwnPassword(){
  if(passwordBusy.value)return
  passwordError.value=''
  passwordNotice.value=''
  if(passwordDraft.value.next!==passwordDraft.value.confirm){passwordError.value=t('apps.passwordMismatch');return}
  if(passwordDraft.value.next.length<12){passwordError.value=t('apps.passwordShort');return}
  passwordBusy.value=true
  try{
    await api.changePassword(passwordDraft.value.current,passwordDraft.value.next)
    passwordDraft.value={current:'',next:'',confirm:''}
    passwordNotice.value=t('apps.passwordDone')
  }catch(e){passwordError.value=describeError(e)}
  finally{passwordBusy.value=false}
}
/** 管理员：微应用包发布与可信应用源维护。 */
const adminPackages=ref<MicroApp[]>([]),adminSources=ref<TrustedSource[]>([]),packageFile=ref<File|null>(null),packageBusy=ref(false),sourceDraft=ref({name:'',url:''}),sourceBusy=ref(false)
function onPackageSelected(event:Event){const input=event.target as HTMLInputElement;packageFile.value=input.files&&input.files[0]?input.files[0]:null}
async function loadAdminMicroApps(){if(!isAdmin.value)return;try{const [packages,sources]=await Promise.all([adminApi.microApps(),adminApi.sources()]);adminPackages.value=packages;adminSources.value=sources}catch(e){fail(e)}}
async function uploadMicroPackage(){
  if(packageBusy.value||!packageFile.value)return
  packageBusy.value=true
  try{await adminApi.uploadMicroApp(packageFile.value);packageFile.value=null;await loadAdminMicroApps();await loadApps();showToast(t('apps.uploadDone'))}
  catch(e){fail(e)}
  finally{packageBusy.value=false}
}
async function togglePackage(item:MicroApp){
  if(packageBusy.value)return
  packageBusy.value=true
  try{await adminApi.updateMicroApp(item.id,!item.enabled);await loadAdminMicroApps();await loadApps();dashboard.value=await api.dashboard()}
  catch(e){fail(e)}
  finally{packageBusy.value=false}
}
async function deletePackage(item:MicroApp){
  if(packageBusy.value||!confirm(t('confirm.deleteMicroApp',{name:item.name})))return
  packageBusy.value=true
  try{await adminApi.deleteMicroApp(item.id);await loadAdminMicroApps();await loadApps();dashboard.value=await api.dashboard()}
  catch(e){fail(e)}
  finally{packageBusy.value=false}
}
async function addTrustedSource(){
  if(sourceBusy.value||!sourceDraft.value.name.trim()||!sourceDraft.value.url.trim())return
  sourceBusy.value=true
  try{await adminApi.createSource(sourceDraft.value.name.trim(),sourceDraft.value.url.trim());sourceDraft.value={name:'',url:''};await loadAdminMicroApps();await loadApps()}
  catch(e){fail(e)}
  finally{sourceBusy.value=false}
}
async function removeTrustedSource(source:TrustedSource){
  if(sourceBusy.value||!confirm(t('confirm.deleteSource',{name:source.name})))return
  sourceBusy.value=true
  try{await adminApi.deleteSource(source.id);await loadAdminMicroApps();await loadApps()}
  catch(e){fail(e)}
  finally{sourceBusy.value=false}
}
/** 文本卡片：点击打开详情弹窗，说明与备注在弹窗里完整展示。 */
const noteDetail=ref<Card|null>(null)
function openNoteCard(c:Card){noteDetail.value=c}
/** 单色 Iconify 图标跟随主题取色：深色主题反白、浅色主题压深；彩色图标不受 color 参数影响。 */
function iconSrc(icon:string):string{
  const value=(icon||'').trim()
  if(/^(https?:|\/api\/)/.test(value))return value
  if(value.startsWith('icon:')){
    const name=value.slice(5).replace(/^([^:]+):(.+)$/,'$1/$2')
    if(/^[a-z0-9-]+\/[a-z0-9-]+$/.test(name))return 'https://api.iconify.design/'+name+'.svg?height=48&color='+(theme.value==='dark'?'%23f4f7fc':'%231b2333')
  }
  return ''
}
/** 上传图标（位图 / SVG）保留原始颜色，深色主题下改由浅色瓦片衬底保证对比度。 */
function isUploadIcon(icon:string):boolean{
  return iconSrc(icon).startsWith('/api/v1/uploads/icons/')
}
/** 外链图标常被防盗链拦截，加载失败时退回纯文本，不显示破图占位。 */
const failedIcons=reactive(new Set<string>())
function markIconFailed(src:string){failedIcons.add(src)}
function iconFallback(icon:string):string{
  const value=(icon||'').trim()
  if(!value)return '↗'
  return iconSrc(value)?'↗':value
}
function closeDialogs(){showGroup.value=false;showCard.value=false;loginMode.value=false;forgotMode.value=false}
async function load(){const seq=++loadSeq;loading.value=true;error.value='';try{if(window.location.pathname.replace(/\/$/,'')==='/public'){const data=await api.publicDashboard();if(seq!==loadSeq)return;publicMode.value=true;publicData.value=data;return}const [me,board,rules]=await Promise.all([api.me(),api.dashboard(),networkRulesApi.list().catch(()=>[] as NetworkRule[])]);if(seq!==loadSeq)return;publicMode.value=false;user.value=me;dashboard.value=board;applyMonitorLayout(board);networkRules.value=rules;loadApps()}catch(e){if(seq===loadSeq)fail(e)}finally{if(seq===loadSeq)loading.value=false}}
async function loadApps(){const seq=++appsSeq;appsLoading.value=true;try{const [appList,microList,sourceList]=await Promise.all([api.apps(),microAppsApi.list(),trustedSourcesApi.list()]);if(seq!==appsSeq)return;apps.value=appList;microApps.value=microList;trustedSources.value=sourceList;const seeded:Record<number,Record<string,any>>={};for(const item of microList){if(item.installed)seeded[item.id]={...(item.settings_values||{})}}microSettings.value=seeded;if(appList.some(x=>x.app.key==='quick-notes'&&x.installed&&x.enabled))await loadNotes();if(appList.some(x=>x.app.key==='system-status'&&x.installed&&x.enabled))await loadSystemStatus()}catch(e){if(seq===appsSeq)fail(e)}finally{if(seq===appsSeq)appsLoading.value=false}}
async function loadNotes(){try{notes.value=await notesApi.list()}catch(e){fail(e)}}
async function addNote(){const title=noteTitle.value.trim(),content=noteContent.value.trim();if(!title||!content||notesBusy.value)return;notesBusy.value=true;try{await notesApi.create(title,content);noteTitle.value='';noteContent.value='';notesComposerOpen.value=false;await loadNotes()}catch(e){fail(e)}finally{notesBusy.value=false}}
async function deleteNote(id:number){if(notesBusy.value)return;notesBusy.value=true;try{await notesApi.remove(id);await loadNotes()}catch(e){fail(e)}finally{notesBusy.value=false}}
async function loadSystemStatus(){if(systemBusy.value)return;systemBusy.value=true;systemStatusError.value='';try{systemStatus.value=await systemApi.status()}catch(e){systemStatusError.value=describeError(e)}finally{systemBusy.value=false}}
function runSearch(){
  const q=searchText.value.trim()
  if(!q)return
  const url=searchEngine.value.url.replace('%s',encodeURIComponent(q))
  if(!searchNewWindow.value){window.location.href=url;return}
  window.open(url,'_blank','noopener,noreferrer')
}
function clearSearch(){searchText.value='';engineMenu.value=false}
async function toggleSystem(){showSystem.value=!showSystem.value;engineMenu.value=false;if(showSystem.value){systemSection.value='account';await loadApps();void loadAdminMicroApps()}}
async function installApp(key:string){if(busy.value)return;busy.value=true;try{await api.installApp(key);await loadApps()}catch(e){fail(e)}finally{busy.value=false}}
async function uninstallApp(key:string){if(busy.value||!confirm(t('confirm.uninstallApp')))return;busy.value=true;try{await api.uninstallApp(key);await loadApps()}catch(e){fail(e)}finally{busy.value=false}}
async function toggleApp(item:AppEntry){if(busy.value)return;busy.value=true;try{await api.updateApp(item.app.key,!item.enabled);await loadApps()}catch(e){fail(e)}finally{busy.value=false}}
/** 把微应用放到首页第一个分组；已有卡片时返回 false。分组为空时新建一个。 */
async function placeMicroAppCard(item:MicroApp):Promise<boolean>{
  if(microAppOnDashboard(item))return false
  let groupId=dashboard.value?.groups?.[0]?.id
  if(!groupId){
    await api.createGroup(t('micro.defaultGroup'))
    dashboard.value=await api.dashboard()
    groupId=dashboard.value.groups?.[0]?.id
    if(!groupId)return false
  }
  const size=CARD_SIZES.includes(item.size as CardSize)?item.size as CardSize:'1x1'
  await api.saveCard(groupId,{title:item.name,url:'',description:item.description||'',note:'',icon:item.icon||'↗',kind:'micro_app',size,micro_app_id:item.id,is_public:false,addresses:[]})
  dashboard.value=await api.dashboard()
  return true
}
async function installMicroApp(item:MicroApp){if(busy.value)return;busy.value=true;try{await microAppsApi.install(item.id);await loadApps();if(await placeMicroAppCard(item))showToast(t('micro.addedToHome'))}catch(e){fail(e)}finally{busy.value=false}}
async function addMicroAppToHome(item:MicroApp){if(busy.value)return;busy.value=true;try{if(await placeMicroAppCard(item)){showMicroLibrary.value=false;showToast(t('micro.addedToHome'))}else showToast(t('micro.alreadyOnHome'))}catch(e){fail(e)}finally{busy.value=false}}
async function uninstallMicroApp(item:MicroApp){if(busy.value||!confirm(t('confirm.uninstallMicroApp',{name:item.name})))return;busy.value=true;try{await microAppsApi.uninstall(item.id);await loadApps();dashboard.value=await api.dashboard()}catch(e){fail(e)}finally{busy.value=false}}
async function toggleMicroApp(item:MicroApp){if(busy.value)return;busy.value=true;try{await microAppsApi.toggle(item.id,!item.installation_enabled);await loadApps()}catch(e){fail(e);void loadApps()}finally{busy.value=false}}
/** 同一个微应用可以同时出现在多张卡片里，所以按 iframe 记录所属应用。 */
const microFrames=new Map<HTMLIFrameElement,number>()
function registerMicroFrame(appId:number,el:Element|ComponentPublicInstance|null){if(el instanceof HTMLIFrameElement)microFrames.set(el,appId)}
function liveMicroFrames(appId:number):HTMLIFrameElement[]{
  const out:HTMLIFrameElement[]=[]
  for(const [frame,id] of microFrames){if(!frame.isConnected){microFrames.delete(frame);continue}if(id===appId)out.push(frame)}
  return out
}
function microSettingValues(item:MicroApp):Record<string,any>{const existing=microSettings.value[item.id];if(existing)return existing;const seeded:Record<string,any>={...(item.settings_values||{})};for(const spec of item.settings||[]){if(!(spec.key in seeded))seeded[spec.key]=spec.default}microSettings.value[item.id]=seeded;return seeded}
/** postMessage 只能传纯数据，item 是 Vue 响应式代理，需先转成普通对象。 */
function postMicroInit(item:MicroApp){
  const payload=JSON.parse(JSON.stringify({source:'sun-panel-host',type:'init',app:{id:item.id,key:item.key,name:item.name,version:item.version,forms:item.forms||['widget'],settings:item.settings_values||{}}}))
  for(const frame of liveMicroFrames(item.id))frame.contentWindow?.postMessage(payload,'*')
}
/** 宿主页只响应自己渲染的 iframe；真正的权限检查在后端按清单权限执行。 */
async function onMicroMessage(event:MessageEvent){
  const data=event.data as {source?:string;type?:string;id?:unknown;method?:string;params?:Record<string,unknown>}|null
  if(!data||data.source!=='sun-panel-app'||data.type!=='call'||!event.source)return
  let appId:number|null=null
  for(const [frame,id] of microFrames){
    if(!frame.isConnected){microFrames.delete(frame);continue}
    if(frame.contentWindow===event.source){appId=id;break}
  }
  if(appId===null)return
  const target=event.source as Window,item=microApps.value.find(x=>x.id===appId)
  const reply=(ok:boolean,result?:unknown,error?:string)=>{(target as Window).postMessage({source:'sun-panel-host',type:'result',id:data.id,ok,result,error},'*')}
  if(!item||!item.installed||!item.installation_enabled){reply(false,undefined,'micro_app_not_available');return}
  const params=data.params||{},method=String(data.method||'')
  try{
    if(method==='storage.list'){reply(true,await microAppsApi.data(appId));return}
    if(method==='storage.get'){const rows=await microAppsApi.data(appId),key=String(params.key||'');reply(true,key in rows?rows[key]:null);return}
    if(method==='storage.set'){await microAppsApi.setData(appId,String(params.key||''),params.value);reply(true,true);return}
    if(method==='storage.remove'){try{await microAppsApi.removeData(appId,String(params.key||''))}catch(e){if(!(e instanceof ApiError&&e.code==='micro_app_data_not_found'))throw e}reply(true,true);return}
    if(method==='settings.get'){const result=await microAppsApi.settings(appId);item.settings_values=result.values;microSettings.value[appId]={...result.values};reply(true,result.values);return}
    if(method==='notes.list'){reply(true,await microAppsApi.platformNotes(appId));return}
    if(method==='dashboard.get'){reply(true,await microAppsApi.platformDashboard(appId));return}
    if(method==='network.fetch'){
      const result=await microAppsApi.networkFetch(appId,String(params.url||''),String(params.method||'GET'),(params.headers||{}) as Record<string,string>,typeof params.body==='string'?params.body:'')
      reply(true,result);return
    }
    reply(false,undefined,'micro_app_unknown_method')
  }catch(e){const code=e instanceof ApiError&&e.code?e.code:'micro_app_api_failed';reply(false,undefined,code);if(code==='micro_app_not_installed'||code==='micro_app_not_found')void loadApps()}
}
async function saveMicroSettings(item:MicroApp){
  if(microSettingBusy.value!==null)return
  if(!item.installed||!item.installation_enabled){void loadApps();return}
  microSettingBusy.value=item.id
  try{
    const result=await microAppsApi.updateSettings(item.id,microSettingValues(item))
    item.settings_values=result.values
    microSettings.value[item.id]={...result.values}
    postMicroInit(item)
    showToast(t('micro.settingsSaved'))
  }catch(e){fail(e)}finally{microSettingBusy.value=null}
}

async function login(){if(busy.value)return;busy.value=true;error.value='';try{await api.login(email.value,password.value);loginMode.value=false;bootstrapMode.value=false;password.value='';await load()}catch(e){fail(e)}finally{busy.value=false}}
async function bootstrap(){if(busy.value)return;busy.value=true;error.value='';try{await api.bootstrap(bootstrapToken.value,email.value,bootstrapName.value,password.value);await api.login(email.value,password.value);loginMode.value=false;bootstrapMode.value=false;bootstrapToken.value='';password.value='';await load()}catch(e){fail(e)}finally{busy.value=false}}
async function logout(){try{await api.logout()}catch{/* 本地状态必须清除，否则会停留在已失效的会话界面上 */}user.value=null;dashboard.value=null;networkRules.value=[];noteDetail.value=null;showSystem.value=false;searchText.value='';error.value=''}
async function addGroup(){const title=groupTitle.value.trim();if(!title||busy.value)return;busy.value=true;error.value='';try{await api.createGroup(title);showGroup.value=false;groupTitle.value='';dashboard.value=await api.dashboard()}catch(e){fail(e)}finally{busy.value=false}}
function emptyAddress():CardAddress{return {label:'',scope:'default',url:''}}
/** 作用域下拉固定为 default/lan/wan；存量自定义范围仍原样保留显示。 */
const SCOPE_PRESETS=['default','lan','wan']
function resetCard(){editingCard.value=null;cardTitle.value='';cardKind.value='link';cardMicroAppId.value=0;cardAddresses.value=[emptyAddress()];cardDescription.value='';cardNote.value='';cardIcon.value='↗';cardSize.value='1x1';cardPublic.value=false}
function openAddCard(groupId:number){target.value=groupId;resetCard();showCard.value=true}
function loadCardAddresses(card:Card){
  const list=effectiveAddresses(card)
  cardAddresses.value=list.length?list.map(a=>({label:a.label||'',scope:a.scope||'default',url:a.url||''})):[emptyAddress()]
}
function addCardAddress(){if(cardAddresses.value.length>=20)return;cardAddresses.value.push(emptyAddress())}
function removeCardAddress(index:number){cardAddresses.value.splice(index,1)}
function openEditCard(groupId:number,c:Card){target.value=groupId;editingCard.value=c.id;cardTitle.value=c.title;cardKind.value=c.kind==='micro_app'?'micro_app':c.kind==='note'?'note':'link';cardMicroAppId.value=c.micro_app_id||0;loadCardAddresses(c);cardDescription.value=c.description;cardNote.value=c.note||'';cardIcon.value=c.icon||'↗';cardSize.value=c.size as CardInput['size'];cardPublic.value=c.is_public;showCard.value=true}
function onCardMicroAppChange(){
  const item=microApps.value.find(x=>x.id===cardMicroAppId.value)
  if(!item)return
  if(!cardTitle.value.trim())cardTitle.value=item.name
  cardSize.value=CARD_SIZES.includes(item.size as CardSize)?item.size as CardSize:'1x1'
  if(!cardIcon.value.trim()||cardIcon.value==='↗')cardIcon.value=item.icon||'↗'
}
const SCOPE_RE=/^[a-z0-9][a-z0-9_-]{0,31}$/
async function saveCard(){
  if(!target.value||!cardTitle.value.trim()||busy.value)return
  error.value=''
  const kind=cardKind.value
  let addresses:CardAddress[]=[]
  if(kind==='link'){
    addresses=[]
    for(const row of cardAddresses.value){
      const url=row.url.trim()
      if(!url)continue
      const scope=(row.scope||'default').trim().toLowerCase()
      if(!SCOPE_RE.test(scope)){error.value=t('error.badScope');return}
      if(!safeUrl(url)){error.value=t('error.badAddress');return}
      addresses.push({label:row.label.trim(),scope,url})
    }
    if(!addresses.length){error.value=t('error.needAddress');return}
    if(addresses.length>20){error.value=t('error.tooManyAddresses');return}
  }
  if(kind==='micro_app'&&!cardMicroAppId.value){error.value=t('error.pickMicroApp');return}
  busy.value=true;error.value=''
  try{
    const primary=addresses[0]?.url||'',lan=addresses.find(a=>a.scope==='lan')?.url||'',wan=addresses.find(a=>a.scope==='wan')?.url||''
    const input:CardInput={title:cardTitle.value.trim(),url:primary,url_lan:lan,url_wan:wan,description:cardDescription.value.trim(),note:cardNote.value.trim(),icon:cardIcon.value.trim(),kind,size:cardSize.value,micro_app_id:kind==='micro_app'?cardMicroAppId.value:0,is_public:cardPublic.value,addresses}
    await api.saveCard(target.value,input,editingCard.value||undefined)
    showCard.value=false;resetCard();dashboard.value=await api.dashboard()
  }catch(e){fail(e)}finally{busy.value=false}
}
function openCard(c:Card,newTab=true){
  if(c.kind==='note'){openNoteCard(c);return}
  const url=c.kind==='micro_app'?microCardURL(c):resolveCardURL(c)
  if(!url)return
  if(newTab)window.open(url,'_blank','noopener,noreferrer');else window.location.href=url
}
/** 卡片正面摘要：1x1 只显示图标和标题，更大的尺寸直接展示说明（文本卡片回落到备注）。 */
function cardFaceText(c:Card):string{if(!c.size||c.size==='1x1')return '';return c.description||c.note||''}
/** 悬停提示：文本卡片显示摘要，链接卡片显示解析后的访问地址。 */
function cardHint(c:Card):string{if(c.kind==='note')return c.description||c.note||t('kind.note');return resolveCardURL(c)||c.title}
function openContextMenu(event:MouseEvent,c:Card,g:Group){event.preventDefault();contextMenu.value={x:event.clientX,y:event.clientY,card:c,group:g}}
function closeContextMenu(){contextMenu.value=null}
async function copyCardLink(c:Card){const url=resolveCardURL(c);if(!url)return;try{await navigator.clipboard.writeText(url);showToast(t('toast.copied'))}catch{fail(new Error(t('toast.copyFailed')))}closeContextMenu()}
function showToast(message:string){toast.value=message;if(toastTimer!==undefined)window.clearTimeout(toastTimer);toastTimer=window.setTimeout(()=>{toast.value=''},1800)}
async function delCard(c:Card){if(!confirm(t('confirm.deleteCard',{name:c.title})))return;try{await api.deleteCard(c.id);dashboard.value=await api.dashboard()}catch(e){fail(e)}}
async function delGroup(g:Group){if(!confirm(t('confirm.deleteGroup',{name:g.title})))return;try{await api.deleteGroup(g.id);dashboard.value=await api.dashboard()}catch(e){fail(e)}}
async function renameGroup(g:Group){const value=prompt(t('prompt.renameGroup'),g.title);if(!value?.trim())return;try{await api.updateGroup(g.id,value.trim());dashboard.value=await api.dashboard()}catch(e){fail(e)}}
function findCardGroup(cardId:number):Group|null{return dashboard.value?.groups.find(g=>g.cards?.some(c=>c.id===cardId))||null}
async function reloadDashboard(){try{const board=await api.dashboard();dashboard.value=board;applyMonitorLayout(board)}catch{/* 回滚刷新失败时保留本地视图，错误已提示 */}}
async function onCardDrop(group:Group,targetCard:Card){
  const cardId=draggedCard.value
  if(cardId===null||!dashboard.value||cardId===targetCard.id)return
  const source=findCardGroup(cardId)
  if(!source)return
  draggedCard.value=null
  if(source.id===group.id){
    const cards=[...group.cards];const from=cards.findIndex(x=>x.id===cardId),to=cards.findIndex(x=>x.id===targetCard.id)
    if(from<0||to<0)return
    const [moved]=cards.splice(from,1);cards.splice(to,0,moved);group.cards=cards
    try{await api.reorderCards(group.id,cards.map(x=>x.id))}catch(e){fail(e);await reloadDashboard()}
    return
  }
  // 跨分组：插入到接收拖拽的卡片之前。
  const position=Math.max(0,group.cards.findIndex(x=>x.id===targetCard.id))
  try{await api.moveCard(cardId,group.id,position);dashboard.value=await api.dashboard()}catch(e){fail(e);await reloadDashboard()}
}
/** 拖到分组空白处：追加到该分组末尾（同组时把卡片移到最后）。 */
async function onCardDropIntoGroup(group:Group){
  const cardId=draggedCard.value
  if(cardId===null||!dashboard.value)return
  const source=findCardGroup(cardId)
  if(!source)return
  draggedCard.value=null
  try{
    if(source.id===group.id)await api.reorderCards(group.id,[...group.cards.filter(c=>c.id!==cardId).map(c=>c.id),cardId])
    else await api.moveCard(cardId,group.id,group.cards?.length||0)
    dashboard.value=await api.dashboard()
  }catch(e){fail(e);await reloadDashboard()}
}
async function onGroupDrop(targetGroup:Group){if(draggedGroup.value===null||draggedGroup.value===targetGroup.id||!dashboard.value)return;const groups=[...dashboard.value.groups];const from=groups.findIndex(x=>x.id===draggedGroup.value),to=groups.findIndex(x=>x.id===targetGroup.id);if(from<0||to<0)return;const [moved]=groups.splice(from,1);groups.splice(to,0,moved);dashboard.value.groups=groups;draggedGroup.value=null;try{await api.reorderGroups(groups.map(x=>x.id))}catch(e){fail(e);await reloadDashboard()}}
function applyMonitorLayout(board:Dashboard){
  const layout=normalizeMonitorLayout(board.monitor_widgets)
  monitorLayout.value=layout
  board.monitor_widgets=layout.map(item=>({...item}))
}
function sizeLabel(size:CardSize):string{return size==='full'?t('field.sizeFull'):size.replace('x',' × ')}
function sizeSpans(size:CardSize,cols:number):{cols:number;rows:number}{
  if(size==='2x1')return {cols:2,rows:1}
  if(size==='1x2')return {cols:1,rows:2}
  if(size==='2x2')return {cols:2,rows:2}
  if(size==='2x4')return {cols:2,rows:4}
  if(size==='full')return {cols,rows:1}
  return {cols:1,rows:1}
}
function sizeFromCells(cols:number,rows:number,gridCols:number,allowTall:boolean):CardSize{
  if(cols>=gridCols)return 'full'
  if(cols>=2)return rows>=3&&allowTall?'2x4':rows>=2?'2x2':'2x1'
  return rows>=2?'1x2':'1x1'
}
function nextSize(size:CardSize,list:CardSize[]):CardSize{
  const index=list.indexOf(size)
  return list[(index+1)%list.length]
}
function setMonitorSize(id:MonitorWidgetId,size:CardSize){
  monitorLayout.value=monitorLayout.value.map(item=>item.id===id?{...item,size}:item)
}
async function saveMonitorLayout(next:MonitorWidget[],previous:MonitorWidget[]){
  monitorLayout.value=next
  if(dashboard.value)dashboard.value.monitor_widgets=next.map(item=>({...item}))
  try{
    const saved=normalizeMonitorLayout((await api.saveMonitorLayout(next))?.monitor_widgets||next)
    monitorLayout.value=saved
    if(dashboard.value)dashboard.value.monitor_widgets=saved.map(item=>({...item}))
    showToast(t('toast.layoutSaved'))
  }catch(e){
    monitorLayout.value=previous
    if(dashboard.value)dashboard.value.monitor_widgets=previous.map(item=>({...item}))
    fail(e);await reloadDashboard()
  }
}
function cycleMonitorSize(id:MonitorWidgetId){
  const current=monitorLayout.value.find(item=>item.id===id)
  if(!current)return
  const previous=monitorLayout.value.map(item=>({...item}))
  const next=monitorLayout.value.map(item=>item.id===id?{...item,size:nextSize(item.size,MONITOR_SIZES)}:item)
  void saveMonitorLayout(next,previous)
}
function moveMonitorWidget(index:number,delta:number){
  const to=index+delta
  if(to<0||to>=monitorLayout.value.length)return
  const previous=monitorLayout.value.map(item=>({...item}))
  const next=monitorLayout.value.map(item=>({...item}))
  const [moved]=next.splice(index,1)
  next.splice(to,0,moved)
  void saveMonitorLayout(next,previous)
}
function onMonitorDrop(targetId:MonitorWidgetId){
  const dragged=draggedMonitor.value
  draggedMonitor.value=null
  if(!dragged||dragged===targetId)return
  const from=monitorLayout.value.findIndex(item=>item.id===dragged),to=monitorLayout.value.findIndex(item=>item.id===targetId)
  if(from<0||to<0)return
  const previous=monitorLayout.value.map(item=>({...item}))
  const next=monitorLayout.value.map(item=>({...item}))
  const [moved]=next.splice(from,1)
  next.splice(to,0,moved)
  void saveMonitorLayout(next,previous)
}
function startMonitorSizeDrag(event:PointerEvent,widget:{id:MonitorWidgetId;size:CardSize}){
  const el=event.currentTarget as HTMLElement|null
  const grid=el?.closest('.sun-monitor-grid') as HTMLElement|null
  if(!grid)return
  const origin=widget.size
  const previous=monitorLayout.value.map(item=>({...item}))
  beginSizePointerDrag(event,grid,origin,false,
    size=>setMonitorSize(widget.id,size),
    ()=>void saveMonitorLayout(monitorLayout.value.map(item=>({...item})),previous),
    ()=>cycleMonitorSize(widget.id))
}
function startCardSizeDrag(event:PointerEvent,card:Card,group:Group){
  const el=event.currentTarget as HTMLElement|null
  const grid=el?.closest('.sun-grid') as HTMLElement|null
  if(!grid)return
  const origin=card.size
  beginSizePointerDrag(event,grid,origin,true,
    size=>{card.size=size},
    size=>void saveCardSize(card,group,size,origin),
    ()=>cycleCardSize(card,group))
}
function cycleCardSize(card:Card,group:Group){
  const size=nextSize(card.size,CARD_SIZES)
  void saveCardSize(card,group,size,card.size)
}
async function saveCardSize(card:Card,group:Group,size:CardSize,previous:CardSize){
  card.size=size
  try{
    const input:CardInput={
      title:card.title,url:card.url,url_lan:card.url_lan||'',url_wan:card.url_wan||'',
      description:card.description||'',note:card.note||'',icon:card.icon||'↗',
      kind:card.kind as CardInput['kind'],size,micro_app_id:card.micro_app_id||0,is_public:!!card.is_public,
      addresses:card.kind==='link'?effectiveAddresses(card).map(address=>({label:address.label||'',scope:address.scope||'default',url:address.url||''})):[]
    }
    await api.saveCard(group.id,input,card.id)
    showToast(t('toast.layoutSaved'))
  }catch(e){
    card.size=previous
    fail(e);await reloadDashboard()
  }
}
function beginSizePointerDrag(event:PointerEvent,grid:HTMLElement,origin:CardSize,allowTall:boolean,onPreview:(size:CardSize)=>void,onCommit:(size:CardSize)=>void,onCycle:()=>void){
  if(event.isPrimary===false||(event.pointerType==='mouse'&&event.button!==0))return
  const style=getComputedStyle(grid)
  const tracks=style.gridTemplateColumns.split(/\s+/).filter(value=>value&&value!=='none')
  const gridCols=Math.max(1,tracks.length)
  const width=grid.getBoundingClientRect().width
  const track=Number.parseFloat(tracks[0])||width/gridCols
  const colGap=Number.parseFloat(style.columnGap)||18
  const rowGap=Number.parseFloat(style.rowGap)||16
  const start=sizeSpans(origin,gridCols)
  const el=event.currentTarget as HTMLElement|null
  // 行高用被拖动卡片自身的实际高度推算：monitor 网格的行高远小于列宽，
  // 之前按列宽换算行数，向上拖动一百多像素也减不了一行，卡片看起来无法缩小。
  const card=el?.closest('.sun-metric,.sun-card-item') as HTMLElement|null
  const cardHeight=card?.getBoundingClientRect().height||0
  const rowUnit=cardHeight>0?cardHeight/start.rows:Math.max(64,track)
  const startX=event.clientX,startY=event.clientY
  let last=origin,moved=false,done=false
  const finish=(commit:boolean)=>{
    if(done)return
    done=true
    window.removeEventListener('pointermove',move)
    window.removeEventListener('pointerup',up)
    window.removeEventListener('pointercancel',cancel)
    if(!commit){onPreview(origin);return}
    if(moved&&last!==origin)onCommit(last)
    else if(!moved)onCycle()
  }
  const move=(e:PointerEvent)=>{
    const dCols=Math.round((e.clientX-startX)/(track+colGap))
    const dRows=Math.round((e.clientY-startY)/(rowUnit+rowGap))
    const cols=Math.max(1,Math.min(gridCols,start.cols+dCols))
    const rows=Math.max(1,Math.min(allowTall?4:2,start.rows+dRows))
    const size=sizeFromCells(cols,rows,gridCols,allowTall)
    if(size!==last){last=size;moved=true;onPreview(size)}
  }
  const up=()=>finish(true)
  const cancel=()=>finish(false)
  window.addEventListener('pointermove',move,{passive:true})
  window.addEventListener('pointerup',up,{once:true})
  window.addEventListener('pointercancel',cancel,{once:true})
}
onMounted(()=>{applyTheme();themeMedia.addEventListener('change',onThemeMediaChange);loadAppearance();detectNetwork();load();clockTimer=window.setInterval(()=>{now.value=new Date()},1000);document.addEventListener('click',closeContextMenu);document.addEventListener('scroll',closeContextMenu,true);window.addEventListener('message',onMicroMessage)})
onUnmounted(()=>{if(clockTimer!==undefined)window.clearInterval(clockTimer);if(toastTimer!==undefined)window.clearTimeout(toastTimer);themeMedia.removeEventListener('change',onThemeMediaChange);document.removeEventListener('click',closeContextMenu);document.removeEventListener('scroll',closeContextMenu,true);window.removeEventListener('message',onMicroMessage);microFrames.clear()})
</script>
<template>
<div class="app-shell" :class="{'simple-cards':cardSimpleMode}">
<main class="sun-home">
  <div v-if="publicMode" class="sun-home-inner">
    <header class="sun-header">
      <div class="sun-brandline">
        <span v-if="showSiteLogo&&siteLogoUrl" class="sun-logo sun-logo-image"><img :src="siteLogoUrl" :alt="siteTitle"></span>
        <span v-if="showSiteTitle" class="sun-logo">{{siteTitle}}</span>
        <span v-if="showBrand" class="sun-logo-sep"></span>
        <div class="sun-clock"><strong>{{clockTime}}</strong><span>{{clockDate}} {{clockWeek}}</span></div>
      </div>
      <form v-if="publicData?.groups.length" class="sun-search glass" role="search" @submit.prevent="runSearch" @keydown.esc.prevent="clearSearch">
        <span class="sun-engine" aria-hidden="true"><AppIcon name="search" :size="15"/></span>
        <input v-model="searchText" type="search" autocomplete="off" :placeholder="t('apps.searchPlaceholder')" :aria-label="t('apps.searchPlaceholder')">
        <button v-if="searchText" type="button" class="sun-search-icon" :title="t('apps.clearSearch')" :aria-label="t('apps.clearSearch')" @click="clearSearch"><AppIcon name="close" :size="15"/></button>
        <button type="submit" class="sun-search-icon" :title="t('apps.search')" :aria-label="t('apps.search')"><AppIcon name="search" :size="15"/></button>
      </form>
    </header>
    <div v-if="error" class="sun-notice" role="alert"><span>{{error}}</span><button type="button" class="btn btn-secondary btn-sm" @click="load">{{t('app.retry')}}</button></div>
    <div v-if="loading" class="sun-empty">{{t('app.loading')}}</div>
    <template v-else-if="publicData">
      <section v-for="group in filteredPublicGroups" :key="group.title" class="sun-group">
        <div class="sun-section-head"><h2>{{group.title}}</h2></div>
        <div class="sun-grid">
          <a v-for="card in group.cards" :key="card.url+card.title" class="sun-card-item" :class="'size-'+(card.size||'1x1')" :href="safeUrl(card.url)||undefined" target="_blank" rel="noopener noreferrer" :title="card.description||card.url">
            <span class="sun-card-shell" :class="{ 'upload-tile': isUploadIcon(card.icon) }">
              <span class="sun-card-icon"><img v-if="iconSrc(card.icon)&&!failedIcons.has(iconSrc(card.icon))" :src="iconSrc(card.icon)" alt="" @error="markIconFailed(iconSrc(card.icon))"><template v-else>{{iconFallback(card.icon)}}</template></span>
            </span>
            <span class="sun-card-body">
              <span class="sun-card-label">{{card.title}}</span>
              <span v-if="card.size&&card.size!=='1x1'&&card.description" class="sun-card-desc">{{card.description}}</span>
            </span>
          </a>
        </div>
      </section>
      <p v-if="searchActive && !filteredPublicGroups.length" class="sun-empty">{{t('apps.noResults')}}</p>
      <p v-else-if="!publicData.groups.length" class="sun-empty">{{t('public.empty')}}</p>
    </template>
    <p v-else class="sun-empty">{{t('public.empty')}}</p>
  </div>
  <div v-else class="sun-home-inner">
    <header class="sun-header">
      <div class="sun-brandline">
        <span v-if="showSiteLogo&&siteLogoUrl" class="sun-logo sun-logo-image"><img :src="siteLogoUrl" :alt="siteTitle"></span>
        <span v-if="showSiteTitle" class="sun-logo">{{siteTitle}}</span>
        <span v-if="showBrand" class="sun-logo-sep"></span>
        <div class="sun-clock"><strong>{{clockTime}}</strong><span>{{clockDate}} {{clockWeek}}</span></div>
      </div>
      <form v-if="searchEnabled" class="sun-search glass" role="search" @submit.prevent="runSearch" @keydown.esc.prevent="clearSearch">
        <button type="button" class="sun-engine" :title="t('apps.searchEngine')" :aria-label="t('apps.searchEngine')" @click.stop="engineMenu=!engineMenu"><img v-if="engineIconUrl(searchEngine)" :src="engineIconUrl(searchEngine)" alt="" @error="markEngineIconFailed(searchEngine)"><template v-else>{{searchEngine.short}}</template></button>
        <input v-model="searchText" type="search" autocomplete="off" :placeholder="t('apps.searchPlaceholder')" :aria-label="t('apps.searchPlaceholder')" @input="engineMenu=false">
        <button v-if="searchText" type="button" class="sun-search-icon" :title="t('apps.clearSearch')" :aria-label="t('apps.clearSearch')" @click="clearSearch"><AppIcon name="close" :size="15"/></button>
        <button type="submit" class="sun-search-icon" :title="t('apps.search')" :aria-label="t('apps.search')"><AppIcon name="search" :size="15"/></button>
        <div v-if="engineMenu" class="sun-engine-menu" @click.stop>
          <div class="sun-engine-list">
            <button v-for="engine in searchEngines" :key="engine.id" type="button" class="sun-engine-choice" :class="{active:engine.id===searchEngine.id}" :title="engine.name" :aria-label="engine.name" @click="selectEngine(engine)"><img v-if="engineIconUrl(engine)" :src="engineIconUrl(engine)" alt="" @error="markEngineIconFailed(engine)"><template v-else>{{engine.short}}</template><span>{{engine.name}}</span></button>
          </div>
          <label class="switch sun-engine-check"><input v-model="searchNewWindow" type="checkbox" @change="saveSearchNewWindow"><span class="switch-track"></span><span>{{t('apps.newWindow')}}</span></label>
        </div>
      </form>
    </header>
    <div v-if="error" class="sun-notice" role="alert"><span>{{error}}</span><button type="button" class="btn btn-secondary btn-sm" @click="load">{{t('app.retry')}}</button></div>
    <div v-if="loading" class="sun-empty">{{t('app.loading')}}</div>
    <template v-else>
      <section v-if="notesAppEnabled" class="sun-notes">
        <div class="sun-section-head">
          <h2>{{t('apps.notesTitle')}}</h2>
          <div class="sun-section-tools">
            <button type="button" class="btn btn-secondary btn-sm" @click="notesComposerOpen=!notesComposerOpen"><AppIcon :name="notesComposerOpen?'close':'plus'" :size="13"/>{{notesComposerOpen?t('notes.cancel'):t('notes.add')}}</button>
          </div>
        </div>
        <form v-if="notesComposerOpen" class="sun-note-form glass" @submit.prevent="addNote">
          <input v-model="noteTitle" maxlength="120" required :placeholder="t('notes.titlePlaceholder')" :aria-label="t('notes.titlePlaceholder')">
          <textarea v-model="noteContent" maxlength="4000" required :placeholder="t('notes.contentPlaceholder')" :aria-label="t('notes.contentPlaceholder')"></textarea>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="notesBusy">{{notesBusy?t('notes.saving'):t('notes.save')}}</button>
        </form>
        <div v-if="notes.length" class="sun-notes-list">
          <article v-for="note in notes" :key="note.id" class="sun-note glass">
            <div class="sun-note-head"><strong>{{note.title}}</strong><button type="button" class="icon-btn" @click="deleteNote(note.id)" :disabled="notesBusy" :title="t('notes.delete')" :aria-label="t('notes.delete')"><AppIcon name="trash" :size="14"/></button></div>
            <p>{{note.content}}</p>
            <small>{{new Date(note.updated_at).toLocaleString(locale)}}</small>
          </article>
        </div>
        <p v-else class="sun-notes-empty">{{t('notes.empty')}}</p>
      </section>
      <template v-if="dashboard">
        <section v-for="g in visibleGroups" :key="g.id" class="sun-group" draggable="true" @dragstart="draggedGroup=g.id" @dragover.prevent @drop.stop="onGroupDrop(g)" @dragend="draggedGroup=null">
          <div class="sun-section-head">
            <h2>{{g.title}}</h2>
            <div class="sun-section-tools sun-group-tools">
              <button type="button" class="icon-btn" :title="t('group.addCard')" :aria-label="t('group.addCard')" @click="openAddCard(g.id)"><AppIcon name="plus" :size="15"/></button>
              <button type="button" class="icon-btn" :title="t('group.renameTitle')" :aria-label="t('group.renameTitle')" @click="renameGroup(g)"><AppIcon name="edit" :size="14"/></button>
              <button type="button" class="icon-btn" :title="t('group.deleteTitle')" :aria-label="t('group.deleteTitle')" @click="delGroup(g)"><AppIcon name="trash" :size="14"/></button>
            </div>
          </div>
          <div class="sun-grid" @dragover.prevent @drop.stop="onCardDropIntoGroup(g)">
          <article v-for="c in g.cards" :key="c.id" class="sun-card-item" :class="['size-'+(c.size||'1x1'),{'note-card':c.kind==='note','micro-card':c.kind==='micro_app','missing-card':c.lucky_missing}]" tabindex="0" role="link" draggable="true" :title="cardHint(c)" @dragstart.stop="draggedCard=c.id" @dragover.prevent @drop.stop="onCardDrop(g,c)" @dragend="draggedCard=null" @click="openCard(c)" @keydown.enter.prevent="openCard(c)" @contextmenu.prevent.stop="openContextMenu($event,c,g)">
            <template v-if="c.kind==='micro_app'">
              <span class="micro-card-head"><span v-if="microCardGlyph(c)" class="micro-card-glyph">{{microCardGlyph(c)}}</span><AppIcon v-else name="layers" :size="14"/><span class="micro-card-title">{{c.title}}</span></span>
              <iframe v-if="microCardReady(c)" :ref="el=>registerMicroFrame(c.micro_app_id||0,el)" class="micro-card-frame" :src="microCardURL(c)" sandbox="allow-scripts" loading="lazy" referrerpolicy="no-referrer" :title="c.title" @load="onMicroCardLoad(c)"></iframe>
              <span v-else class="micro-card-empty">{{microCardHint(c)}}</span>
            </template>
            <template v-else>
              <span class="sun-card-shell" :class="{ 'upload-tile': isUploadIcon(c.icon) }">
                <span class="sun-card-icon"><img v-if="iconSrc(c.icon)&&!failedIcons.has(iconSrc(c.icon))" :src="iconSrc(c.icon)" alt="" @error="markIconFailed(iconSrc(c.icon))"><template v-else>{{iconFallback(c.icon)}}</template></span>
              </span>
              <span class="sun-card-body">
                <span class="sun-card-label">{{c.title}}</span>
                <span v-if="cardFaceText(c)" class="sun-card-desc">{{cardFaceText(c)}}</span>
              </span>
            </template>
              <span class="sun-card-actions">
                <button type="button" class="icon-btn" :title="t('card.edit')" :aria-label="t('card.edit')" @click.stop="openEditCard(g.id,c)"><AppIcon name="edit" :size="13"/></button>
                <button type="button" class="icon-btn" :title="t('card.delete')" :aria-label="t('card.delete')" @click.stop="delCard(c)"><AppIcon name="close" :size="13"/></button>
              </span>
              <button type="button" class="sun-card-resize" draggable="false" :title="t('card.resize',{size:sizeLabel(c.size)})" :aria-label="t('card.resize',{size:sizeLabel(c.size)})" @pointerdown.stop.prevent="startCardSizeDrag($event,c,g)" @click.stop @dragstart.stop.prevent @keydown.enter.prevent.stop="cycleCardSize(c,g)" @keydown.space.prevent.stop="cycleCardSize(c,g)"><AppIcon name="expand" :size="12"/></button>
              <span v-if="c.lucky_missing" class="sun-card-missing">失效</span>
            </article>
            <button v-if="!g.cards?.length" type="button" class="sun-add-card" :title="t('group.addCard')" :aria-label="t('group.addCard')" @click="openAddCard(g.id)"><AppIcon name="plus" :size="20"/></button>
          </div>
        </section>
        <p v-if="searchActive && !visibleGroups.length" class="sun-empty">{{t('apps.noResults')}}</p>
        <div v-if="!searchActive" class="sun-add-row">
          <button type="button" class="sun-add-group" @click="showGroup=true"><span class="add-chip"><AppIcon name="plus" :size="14"/></span>{{t('group.addGroup')}}</button>
          <button type="button" class="sun-add-micro" @click="openMicroLibrary"><span class="add-chip"><AppIcon name="plus" :size="14"/></span>{{t('apps.microAdd')}}</button>
        </div>
      </template>
      <div v-else class="sun-empty">
        <h2>{{t('empty.title')}}</h2><p>{{t('empty.subtitle')}}</p>
        <button type="button" class="btn btn-primary" @click="loginMode=true;bootstrapMode=true">{{t('empty.bootstrap')}}</button>
        <button type="button" class="btn btn-secondary" @click="loginMode=true;bootstrapMode=false">{{t('empty.login')}}</button>
      </div>
      <section v-if="systemMonitorEnabled" class="sun-monitor">
        <div class="sun-section-head">
          <h2>{{t('apps.systemTitle')}}</h2>
          <div class="sun-section-tools">
            <span class="hint">{{t('monitor.layoutHint')}}</span>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="systemBusy" @click="loadSystemStatus"><AppIcon name="refresh" :size="13"/>{{systemBusy?t('apps.refreshing'):t('apps.refresh')}}</button>
          </div>
        </div>
        <p v-if="systemStatusError" class="sun-monitor-error">{{systemStatusError}}</p>
        <div v-else-if="systemStatus && hostMetrics" class="sun-monitor-grid">
          <article v-for="(w,index) in monitorWidgets" :key="w.id" class="sun-metric glass" :class="['m-size-'+w.size,{dragging:draggedMonitor===w.id}]" draggable="true" @dragstart.stop="draggedMonitor=w.id" @dragover.prevent @drop.stop="onMonitorDrop(w.id)" @dragend="draggedMonitor=null">
            <div class="sun-metric-top">
              <span class="sun-metric-grip" aria-hidden="true"><AppIcon name="grip" :size="14"/></span>
              <div class="sun-metric-actions">
                <button type="button" class="icon-btn" :disabled="index===0" :title="t('monitor.movePrev')" :aria-label="t('monitor.movePrev')" @click.stop="moveMonitorWidget(index,-1)" @dragstart.stop.prevent><AppIcon name="chevron-left" :size="14"/></button>
                <button type="button" class="icon-btn" :disabled="index===monitorWidgets.length-1" :title="t('monitor.moveNext')" :aria-label="t('monitor.moveNext')" @click.stop="moveMonitorWidget(index,1)" @dragstart.stop.prevent><AppIcon name="chevron-right" :size="14"/></button>
              </div>
            </div>
            <div class="sun-metric-title"><span>{{w.title}}</span><b>{{w.value}}</b></div>
            <div class="sun-bar"><span :style="{width:w.percent+'%'}"></span></div>
            <small>{{w.detail}}</small>
            <button type="button" class="sun-metric-resize" draggable="false" :title="t('monitor.resize',{size:sizeLabel(w.size)})" :aria-label="t('monitor.resize',{size:sizeLabel(w.size)})" @pointerdown.stop.prevent="startMonitorSizeDrag($event,w)" @click.stop @dragstart.stop.prevent @keydown.enter.prevent.stop="cycleMonitorSize(w.id)" @keydown.space.prevent.stop="cycleMonitorSize(w.id)"><AppIcon name="expand" :size="12"/></button>
          </article>
        </div>
        <p v-else-if="!systemBusy" class="sun-monitor-error">{{t('status.hint')}}</p>
      </section>
    </template>
  </div>
  <div v-if="!publicMode" class="sun-floating">
    <button type="button" class="sun-fab sun-fab-pill" :title="endpointLabel" :aria-label="endpointLabel" @click="cycleEndpoint"><AppIcon name="swap" :size="15"/><span class="sun-fab-dot" :class="'mode-'+endpointMode"></span></button>
    <button type="button" class="sun-fab" :title="t('nav.system')" :aria-label="t('nav.system')" @click="toggleSystem"><AppIcon name="grid" :size="16"/></button>
  </div>
  <div v-else class="sun-floating">
    <button type="button" class="sun-fab" :title="t('app.login')" :aria-label="t('app.login')" @click="goLogin"><AppIcon name="lock" :size="15"/></button>
  </div>
</main>
<div v-if="showSystem && user" class="sun-apps-layer" @click.self="showSystem=false" @keydown.esc.stop="showSystem=false">
  <section class="sun-apps-dialog" role="dialog" aria-modal="true" :aria-label="t('apps.title')">
    <header class="sun-apps-top">
      <div><p class="overline">{{t('apps.overline')}}</p><h2>{{t('apps.title')}}</h2><p class="subheading">{{t('apps.subtitle')}}</p></div>
      <button type="button" class="icon-btn sun-apps-close" :aria-label="t('apps.collapse')" @click="showSystem=false"><AppIcon name="close" :size="16"/></button>
    </header>
    <div class="sun-apps-body">
      <aside class="sun-apps-nav">
        <button type="button" :class="{active:systemSection==='account'}" @click="systemSection='account'"><AppIcon name="user" :size="15"/>{{t('apps.tabAccount')}}</button>
        <button type="button" :class="{active:systemSection==='apps'}" @click="systemSection='apps'"><AppIcon name="grid" :size="15"/>{{t('apps.tabApps')}}</button>
        <template v-if="isAdmin">
          <button type="button" :class="{active:systemSection==='settings'}" @click="systemSection='settings'"><AppIcon name="settings" :size="15"/>{{t('apps.tabSettings')}}</button>
          <button type="button" :class="{active:systemSection==='users'}" @click="systemSection='users'"><AppIcon name="users" :size="15"/>{{t('apps.tabUsers')}}</button>
          <button type="button" :class="{active:systemSection==='import'}" @click="systemSection='import'"><AppIcon name="upload" :size="15"/>{{t('apps.tabImport')}}</button>
        </template>
        <span class="sun-apps-nav-spacer"></span>
        <button type="button" @click="logout"><AppIcon name="logout" :size="15"/>{{t('nav.logout')}}</button>
      </aside>
      <div class="sun-apps-content">
        <template v-if="systemSection==='account'">
          <div class="sun-account-card">
            <span class="sun-account-avatar">{{(user.display_name||user.email).slice(0,1).toUpperCase()}}</span>
            <div><strong>{{user.display_name||user.email}}</strong><p>{{user.email}}</p></div>
          </div>
          <h3 class="section-title">{{t('apps.preferences')}}</h3>
          <div class="setting-row">
            <span>{{t('apps.themeMode')}}</span>
            <div class="setting-control">
              <div class="segmented" role="group" :aria-label="t('apps.themeMode')">
                <button type="button" class="segment" :class="{active:themeMode==='light'}" @click="setThemeMode('light')"><AppIcon name="sun" :size="13"/>{{t('theme.light')}}</button>
                <button type="button" class="segment" :class="{active:themeMode==='dark'}" @click="setThemeMode('dark')"><AppIcon name="moon" :size="13"/>{{t('theme.dark')}}</button>
                <button type="button" class="segment" :class="{active:themeMode==='system'}" @click="setThemeMode('system')"><AppIcon name="monitor" :size="13"/>{{t('theme.system')}}</button>
              </div>
            </div>
          </div>
          <label class="setting-row">
            <span>{{t('apps.cardSimpleMode')}}</span>
            <div class="setting-control"><input type="checkbox" :checked="cardSimpleMode" @change="onCardSimpleChange"></div>
          </label>
          <div class="form-row">
            <button type="button" class="btn btn-secondary" @click="setLang(lang==='zh'?'en':'zh')">{{lang==='zh'?t('lang.switchToEn'):t('lang.switchToZh')}}</button>
            <button type="button" class="btn btn-secondary" @click="showSystem=false;openRules()">{{t('nav.rules')}}</button>
          </div>
          <h3 class="section-title">{{t('nav.endpointGroup')}}</h3>
          <div class="segmented" role="group" :aria-label="t('nav.endpointGroup')">
            <button type="button" class="segment" :class="{active:endpointMode==='auto'}" :title="t('endpoint.autoHint')" @click="setEndpointMode('auto')">{{t('endpoint.auto')}}</button>
            <button type="button" class="segment" :class="{active:endpointMode==='lan'}" :title="t('endpoint.lanHint')" @click="setEndpointMode('lan')">{{t('endpoint.lan')}}</button>
            <button type="button" class="segment" :class="{active:endpointMode==='wan'}" :title="t('endpoint.wanHint')" @click="setEndpointMode('wan')">{{t('endpoint.wan')}}</button>
          </div>
          <p class="hint">{{t('apps.accountHint')}}</p>
          <h3 class="section-title">{{t('apps.searchEngines')}}</h3>
          <ul class="list sun-engine-list">
            <li v-for="engine in searchEngines" :key="engine.id" class="list-row">
              <span class="badge sun-engine-badge"><img v-if="engineIconUrl(engine)" :src="engineIconUrl(engine)" alt="" @error="markEngineIconFailed(engine)"><template v-else>{{engine.short}}</template></span>
              <div class="meta"><strong>{{engine.name}}</strong><small>{{engine.url}}</small></div>
              <div class="list-actions"><button type="button" class="btn btn-ghost btn-sm" :disabled="searchEngines.length<=1" :aria-label="t('apps.removeEngine')" @click="removeSearchEngine(engine)">{{t('apps.removeEngine')}}</button></div>
            </li>
          </ul>
          <form class="form-row" @submit.prevent="addSearchEngine">
            <input v-model="engineDraft.name" required :placeholder="t('apps.engineName')" :aria-label="t('apps.engineName')">
            <input v-model="engineDraft.short" required maxlength="2" :placeholder="t('apps.engineShort')" :aria-label="t('apps.engineShort')">
            <input v-model="engineDraft.url" required :placeholder="t('apps.engineUrl')" :aria-label="t('apps.engineUrl')">
            <input v-model="engineDraft.icon" :placeholder="t('apps.engineIcon')" :aria-label="t('apps.engineIcon')">
            <button type="submit" class="btn btn-primary">{{t('apps.addEngine')}}</button>
          </form>
          <p v-if="engineError" class="alert alert-error">{{engineError}}</p>
          <p class="hint">{{t('apps.engineHint')}}</p>
          <h3 class="section-title">{{t('apps.passwordTitle')}}</h3>
          <form class="form-row" @submit.prevent="changeOwnPassword">
            <input v-model="passwordDraft.current" type="password" required autocomplete="current-password" :placeholder="t('apps.passwordCurrent')" :aria-label="t('apps.passwordCurrent')">
            <input v-model="passwordDraft.next" type="password" required minlength="12" autocomplete="new-password" :placeholder="t('apps.passwordNew')" :aria-label="t('apps.passwordNew')">
            <input v-model="passwordDraft.confirm" type="password" required minlength="12" autocomplete="new-password" :placeholder="t('apps.passwordConfirm')" :aria-label="t('apps.passwordConfirm')">
            <button type="submit" class="btn btn-primary" :disabled="passwordBusy">{{passwordBusy?t('apps.passwordSaving'):t('apps.passwordSubmit')}}</button>
          </form>
          <p v-if="passwordError" class="alert alert-error">{{passwordError}}</p>
          <p v-if="passwordNotice" class="alert alert-info">{{passwordNotice}}</p>
          <p class="hint">{{t('apps.passwordHint')}}</p>
        </template>
        <template v-else-if="systemSection==='apps'">
          <div v-if="appsLoading" class="sun-empty">{{t('apps.loading')}}</div>
          <div v-else class="apps-grid">
            <article v-for="item in apps" :key="item.app.key" class="app-tile">
              <div class="app-tile-top"><span class="app-icon"><AppIcon :name="item.app.icon==='clock'?'clock':item.app.icon==='activity'?'activity':item.app.icon==='search'?'search':'edit'" :size="18"/></span><span class="app-category">{{item.app.category}}</span></div>
              <h3>{{item.app.name}}</h3><p>{{item.app.description}}</p>
              <div class="app-tile-actions"><button v-if="!item.installed" type="button" class="btn btn-primary btn-sm" :disabled="busy" @click="installApp(item.app.key)">{{t('apps.install')}}</button><template v-else><button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="toggleApp(item)">{{item.enabled?t('apps.disable'):t('apps.enable')}}</button><button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="uninstallApp(item.app.key)">{{t('apps.uninstall')}}</button></template></div>
            </article>
          </div>
          <div v-if="trustedSources.length" class="trusted-sources">
            <p class="overline">{{t('apps.trustedOverline')}}</p>
            <a v-for="source in trustedSources" :key="source.id" class="trusted-link" :href="safeUrl(source.url)||undefined" target="_blank" rel="noopener noreferrer">{{source.name}}<AppIcon name="external" :size="12"/></a>
            <p class="hint">{{t('apps.trustedHint')}}</p>
          </div>
          <template v-if="isAdmin">
            <h3 class="section-title">{{t('apps.adminApps')}}</h3>
            <form class="form-row" @submit.prevent="uploadMicroPackage">
              <input type="file" accept=".zip,application/zip" required :aria-label="t('apps.uploadMicro')" @change="onPackageSelected">
              <button type="submit" class="btn btn-primary" :disabled="packageBusy||!packageFile">{{packageBusy?t('apps.uploading'):t('apps.uploadMicro')}}</button>
            </form>
            <p class="hint">{{t('apps.uploadHint')}}</p>
            <h4 class="section-subtitle">{{t('apps.packagesTitle')}}</h4>
            <ul class="list">
              <li v-for="item in adminPackages" :key="item.id" class="list-row">
                <span class="meta"><strong>{{item.name}}</strong><small>{{item.key}} · {{item.version}}</small></span>
                <span class="list-actions"><button type="button" class="btn btn-secondary btn-sm" :disabled="packageBusy" @click="togglePackage(item)">{{item.enabled?t('apps.disable'):t('apps.enable')}}</button><button type="button" class="btn btn-danger btn-sm" :disabled="packageBusy" @click="deletePackage(item)">{{t('apps.delete')}}</button></span>
              </li>
            </ul>
            <h4 class="section-subtitle">{{t('apps.sourcesTitle')}}</h4>
            <form class="form-row" @submit.prevent="addTrustedSource">
              <input v-model="sourceDraft.name" required maxlength="80" :placeholder="t('apps.sourceName')" :aria-label="t('apps.sourceName')">
              <input v-model="sourceDraft.url" type="url" required :placeholder="t('apps.sourceUrl')" :aria-label="t('apps.sourceUrl')">
              <button type="submit" class="btn btn-primary" :disabled="sourceBusy">{{t('apps.sourceAdd')}}</button>
            </form>
            <ul class="list">
              <li v-for="source in adminSources" :key="source.id" class="list-row">
                <span class="meta"><strong>{{source.name}}</strong><small>{{source.url}}</small></span>
                <span class="list-actions"><button type="button" class="btn btn-danger btn-sm" :disabled="sourceBusy" @click="removeTrustedSource(source)">{{t('apps.delete')}}</button></span>
              </li>
            </ul>
          </template>
          <p class="hint">{{t('apps.footnote')}}</p>
        </template>
        <AdminSections v-else :section="adminSection" @appearance-changed="loadAppearance" />
      </div>
    </div>
  </section>
</div>
<div v-if="showMicroLibrary && user" class="sun-apps-layer" @click.self="showMicroLibrary=false" @keydown.esc.stop="showMicroLibrary=false">
  <section class="sun-apps-dialog" role="dialog" aria-modal="true" :aria-label="t('apps.microTitle')">
    <header class="sun-apps-top">
      <div><p class="overline">{{t('apps.microOverline')}}</p><h2>{{t('apps.microTitle')}}</h2><p class="subheading">{{t('apps.microLibraryHint')}}</p></div>
      <button type="button" class="icon-btn sun-apps-close" :aria-label="t('apps.collapse')" @click="showMicroLibrary=false"><AppIcon name="close" :size="16"/></button>
    </header>
    <div class="sun-apps-body sun-micro-library-body">
      <div class="sun-apps-content">
        <div v-if="appsLoading" class="sun-empty">{{t('apps.loading')}}</div>
        <div v-else-if="microApps.length" class="micro-app-grid">
          <article v-for="item in microApps" :key="item.id" class="app-tile">
            <div class="app-tile-top"><span class="app-icon"><AppIcon name="layers" :size="18"/></span><span class="app-category">{{t('apps.microVersion',{version:item.version})}}</span></div>
            <h3>{{item.name}}</h3><p>{{item.description}}</p>
            <div class="app-tile-actions"><button v-if="!item.installed" type="button" class="btn btn-primary btn-sm" :disabled="busy" @click="installMicroApp(item)">{{t('apps.install')}}</button><template v-else><button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="toggleMicroApp(item)">{{item.installation_enabled?t('apps.disable'):t('apps.enable')}}</button><button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="uninstallMicroApp(item)">{{t('apps.uninstall')}}</button><button v-if="item.installation_enabled&&!microAppOnDashboard(item)" type="button" class="btn btn-primary btn-sm" :disabled="busy" @click="addMicroAppToHome(item)">{{t('micro.addToHome')}}</button></template></div>
            <details v-if="item.installed&&item.installation_enabled&&item.settings?.length" class="micro-app-settings">
              <summary>{{t('micro.settings')}}</summary>
              <template v-for="spec in item.settings" :key="spec.key">
                <label v-if="spec.type==='boolean'" class="check-field"><input type="checkbox" v-model="microSettingValues(item)[spec.key]"><span>{{spec.label}}</span></label>
                <label v-else class="field"><span>{{spec.label}}</span>
                  <select v-if="spec.type==='select'" v-model="microSettingValues(item)[spec.key]"><option v-for="opt in spec.options||[]" :key="opt" :value="opt">{{opt}}</option></select>
                  <input v-else-if="spec.type==='number'" type="number" v-model.number="microSettingValues(item)[spec.key]">
                  <input v-else type="text" v-model="microSettingValues(item)[spec.key]">
                </label>
              </template>
              <button type="button" class="btn btn-primary btn-sm" :disabled="microSettingBusy!==null" @click="saveMicroSettings(item)">{{microSettingBusy===item.id?t('micro.saving'):t('micro.saveSettings')}}</button>
            </details>
          </article>
        </div>
        <p v-else class="sun-empty">{{t('apps.microEmpty')}}</p>
      </div>
    </div>
  </section>
</div>
<div v-if="showMicroSettings && microSettingsApp" class="sun-apps-layer" @click.self="showMicroSettings=false" @keydown.esc.stop="showMicroSettings=false">
  <section class="sun-apps-dialog" role="dialog" aria-modal="true" :aria-label="t('micro.settings')">
    <header class="sun-apps-top">
      <div><p class="overline">{{t('apps.microTitle')}}</p><h2>{{microSettingsApp.name}}</h2><p class="subheading">{{microSettingsApp.description}}</p></div>
      <button type="button" class="icon-btn sun-apps-close" :aria-label="t('apps.collapse')" @click="showMicroSettings=false"><AppIcon name="close" :size="16"/></button>
    </header>
    <div class="sun-apps-body sun-micro-library-body">
      <div class="sun-apps-content">
        <form v-if="microSettingsApp.settings?.length" class="micro-settings-form" @submit.prevent="saveMicroSettings(microSettingsApp)">
          <template v-for="spec in microSettingsApp.settings" :key="spec.key">
            <label v-if="spec.type==='boolean'" class="check-field"><input type="checkbox" v-model="microSettingValues(microSettingsApp)[spec.key]"><span>{{spec.label}}</span></label>
            <label v-else class="field"><span>{{spec.label}}</span>
              <select v-if="spec.type==='select'" v-model="microSettingValues(microSettingsApp)[spec.key]"><option v-for="opt in spec.options||[]" :key="opt" :value="opt">{{opt}}</option></select>
              <input v-else-if="spec.type==='number'" type="number" v-model.number="microSettingValues(microSettingsApp)[spec.key]">
              <input v-else type="text" v-model="microSettingValues(microSettingsApp)[spec.key]">
            </label>
          </template>
          <div class="dialog-actions"><button type="submit" class="btn btn-primary" :disabled="microSettingBusy!==null">{{microSettingBusy===microSettingsApp.id?t('micro.saving'):t('micro.saveSettings')}}</button></div>
        </form>
        <p v-else class="sun-empty">{{t('micro.noSettings')}}</p>
      </div>
    </div>
  </section>
</div>
<div v-if="contextMenu" class="context-menu" role="menu" :style="{left:contextMenu.x+'px',top:contextMenu.y+'px'}" @click.stop>
<p class="context-title">{{contextMenu.card.title}}</p>
<template v-if="contextMenu.card.kind==='note'"><button role="menuitem" @click="openCard(contextMenu.card);closeContextMenu()"><AppIcon name="note" :size="14"/>{{t('menu.viewDetail')}}</button></template>
<template v-else-if="contextMenu.card.kind==='micro_app'">
<button role="menuitem" @click="openCard(contextMenu.card);closeContextMenu()"><AppIcon name="external" :size="14"/>{{t('menu.openNewTab')}}</button>
<button v-if="microCardReady(contextMenu.card)" role="menuitem" @click="openMicroSettingsForCard(contextMenu.card);closeContextMenu()"><AppIcon name="settings" :size="14"/>{{t('micro.settings')}}</button>
<button role="menuitem" @click="openMicroLibrary();closeContextMenu()"><AppIcon name="layers" :size="14"/>{{t('apps.microAdd')}}</button>
</template>
<template v-else>
<button role="menuitem" @click="openCard(contextMenu.card);closeContextMenu()"><AppIcon name="external" :size="14"/>{{t('menu.openNewTab')}}</button>
<button role="menuitem" @click="openCard(contextMenu.card,false);closeContextMenu()"><AppIcon name="arrow-right" :size="14"/>{{t('menu.openHere')}}</button>
<button role="menuitem" @click="copyCardLink(contextMenu.card)"><AppIcon name="link" :size="14"/>{{t('menu.copyLink')}}</button>
<div v-if="contextMenu.card.kind==='link'&&effectiveAddresses(contextMenu.card).length" class="context-addresses">
<p class="context-title">{{t('field.addresses')}}</p>
<div v-for="(addr,idx) in effectiveAddresses(contextMenu.card)" :key="idx" class="context-address">
<span class="context-address-label" :title="addr.url">{{scopeLabel(addr.scope)}}{{addr.label?' · '+addr.label:''}}</span>
<div class="context-address-actions">
<button role="menuitem" :title="t('menu.openNewTab')" :aria-label="t('menu.openNewTab')" @click="openAddress(addr.url,'new')"><AppIcon name="external" :size="13"/></button>
<button role="menuitem" :title="t('menu.openHere')" :aria-label="t('menu.openHere')" @click="openAddress(addr.url,'here')"><AppIcon name="arrow-right" :size="13"/></button>
<button role="menuitem" :title="t('menu.openEmbed')" :aria-label="t('menu.openEmbed')" @click="openIframe(contextMenu.card,addr.url)"><AppIcon name="embed" :size="13"/></button>
</div>
</div>
</div>
</template>
<button role="menuitem" @click="openEditCard(contextMenu.group.id,contextMenu.card);closeContextMenu()"><AppIcon name="edit" :size="14"/>{{t('menu.edit')}}</button>
<button role="menuitem" class="danger" @click="delCard(contextMenu.card);closeContextMenu()"><AppIcon name="trash" :size="14"/>{{t('menu.delete')}}</button>
</div>
<div v-if="toast" class="toast" role="status">{{toast}}</div>
<IconPicker v-if="iconPickerOpen" :model-value="cardIcon" @update:model-value="cardIcon=$event" @close="iconPickerOpen=false" />
<datalist id="scope-options"><option value="default"></option><option value="lan"></option><option value="wan"></option></datalist>
<div v-if="showRules" class="modal-backdrop modal-top" @click.self="showRules=false">
<form class="dialog dialog-wide" role="dialog" aria-modal="true" @submit.prevent="saveRules">
<button type="button" class="icon-btn dialog-close" :aria-label="t('dialog.close')" @click="showRules=false"><AppIcon name="close" :size="16"/></button>
<p class="overline">{{t('nav.rules')}}</p><h2>{{t('dialog.rulesTitle')}}</h2>
<p class="hint">{{t('dialog.rulesHint')}}</p>
<p v-if="!rulesDraft.length" class="hint">{{t('rules.empty')}}</p>
<div v-for="(rule,idx) in rulesDraft" :key="idx" class="rule-row">
<input v-model="rule.pattern" maxlength="255" required :placeholder="t('placeholder.rulePattern')" :aria-label="t('field.rulePattern')">
<input v-model="rule.target_scope" maxlength="32" list="scope-options" required :placeholder="t('field.ruleScope')" :aria-label="t('field.ruleScope')">
<label class="check-field"><input v-model="rule.enabled" type="checkbox"><span>{{t('field.ruleEnabled')}}</span></label>
<button type="button" class="icon-btn" :title="t('rules.remove')" :aria-label="t('rules.remove')" @click="removeRuleRow(idx)"><AppIcon name="close" :size="14"/></button>
</div>
<div class="form-row"><button type="button" class="btn btn-secondary" @click="addRuleRow"><span class="add-chip"><AppIcon name="plus" :size="12"/></span>{{t('rules.add')}}</button></div>
<div class="dialog-actions"><button class="btn btn-primary" :disabled="rulesBusy">{{rulesBusy?t('rules.saving'):t('rules.save')}}</button></div>
</form>
</div>
<div v-if="noteDetail" class="modal-backdrop modal-top" @click.self="noteDetail=null">
<div class="dialog dialog-wide note-detail" role="dialog" aria-modal="true">
<button type="button" class="icon-btn dialog-close" :aria-label="t('dialog.close')" @click="noteDetail=null"><AppIcon name="close" :size="16"/></button>
<p class="overline">{{t('kind.note')}}</p><h2>{{noteDetail.title}}</h2>
<p v-if="noteDetail.description" class="note-detail-text">{{noteDetail.description}}</p>
<template v-if="noteDetail.note"><p class="overline note-detail-sub">{{t('field.note')}}</p><p class="note-detail-text">{{noteDetail.note}}</p></template>
<p v-if="!noteDetail.description&&!noteDetail.note" class="hint">{{t('noteDetail.empty')}}</p>
</div>
</div>
<div v-if="iframePreview" class="modal-backdrop modal-top" @click.self="iframePreview=null">
<div class="dialog dialog-wide" role="dialog" aria-modal="true">
<button type="button" class="icon-btn dialog-close" :aria-label="t('dialog.close')" @click="iframePreview=null"><AppIcon name="close" :size="16"/></button>
<p class="overline">{{iframePreview.title}}</p><h2>{{t('menu.openEmbed')}}</h2>
<iframe class="embed-frame" :src="iframePreview.url" :title="iframePreview.title" sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-downloads" referrerpolicy="no-referrer" loading="lazy"></iframe>
<p class="hint">{{iframePreview.url}}</p>
</div>
</div>
<div v-if="showGroup||showCard||loginMode" class="modal-backdrop" @click.self="closeDialogs" @keydown.esc.stop="closeDialogs">
<form :class="['dialog', showCard?'dialog-wide':'']" role="dialog" aria-modal="true" aria-labelledby="dialog-title" @submit.prevent="loginMode?(bootstrapMode?bootstrap():login()):showGroup?addGroup():saveCard()">
<button type="button" class="icon-btn dialog-close" :aria-label="t('dialog.close')" @click="closeDialogs"><AppIcon name="close" :size="16"/></button>
<p class="overline">{{loginMode?t('dialog.overlineAccount'):showGroup?t('dialog.overlineOrganize'):t('dialog.overlineLink')}}</p><h2 id="dialog-title">{{loginMode?(bootstrapMode?t('dialog.bootstrapTitle'):t('dialog.loginTitle')):showGroup?t('dialog.groupTitle'):editingCard?t('dialog.editCardTitle'):t('dialog.addCardTitle')}}</h2>
<template v-if="loginMode">
<label class="field"><span>{{t('field.email')}}</span><input v-model="email" type="email" autocomplete="username" required></label>
<label v-if="bootstrapMode" class="field"><span>{{t('field.displayName')}}</span><input v-model="bootstrapName" maxlength="100" required></label>
<label v-if="bootstrapMode" class="field"><span>{{t('field.bootstrapToken')}}</span><input v-model="bootstrapToken" type="password" required autocomplete="off"></label>
<label class="field"><span>{{t('field.password')}}</span><input v-model="password" type="password" :minlength="bootstrapMode?12:1" :autocomplete="bootstrapMode?'new-password':'current-password'" required></label>
<p v-if="bootstrapMode" class="hint">{{t('field.passwordHint')}}</p>
<button v-if="!bootstrapMode" type="button" class="btn-link" @click="forgotMode=!forgotMode">{{t('login.forgot')}}</button>
<p v-if="!bootstrapMode&&forgotMode" class="hint">{{t('login.forgotHint')}}</p>
</template>
<template v-else-if="showGroup">
<label class="field"><span>{{t('field.groupName')}}</span><input v-model="groupTitle" required maxlength="100" :placeholder="t('placeholder.groupName')"></label>
</template>
<template v-else>
<label class="field"><span>{{t('field.cardName')}}</span><input v-model="cardTitle" required maxlength="120" :placeholder="t('placeholder.cardName')"></label>
<label class="field"><span>{{t('field.kind')}}</span><select v-model="cardKind"><option value="link">{{t('kind.link')}}</option><option value="note">{{t('kind.note')}}</option><option value="micro_app">{{t('kind.microApp')}}</option></select></label>
<p v-if="cardKind==='note'" class="hint">{{t('field.noteKindHint')}}</p>
<template v-if="cardKind==='micro_app'">
<label class="field"><span>{{t('field.microApp')}}</span><select v-model.number="cardMicroAppId" @change="onCardMicroAppChange"><option :value="0" disabled>{{t('field.microAppPick')}}</option><option v-if="cardMicroAppId&&!homeMicroApps.some(x=>x.id===cardMicroAppId)" :value="cardMicroAppId">{{microCardAppById(cardMicroAppId)}}</option><option v-for="item in homeMicroApps" :key="item.id" :value="item.id">{{item.name}}</option></select></label>
<p class="hint">{{homeMicroApps.length?t('field.microAppHint'):t('apps.microDisabled')}}</p>
</template>
<template v-if="cardKind==='link'">
<p class="field-label">{{t('field.addresses')}}</p>
<div v-for="(addr,idx) in cardAddresses" :key="idx" class="address-row">
<select class="address-scope" v-model="addr.scope" :aria-label="t('field.addressScope')"><option v-if="!SCOPE_PRESETS.includes(addr.scope)" :value="addr.scope">{{scopeLabel(addr.scope)}}</option><option value="default">{{t('scope.default')}}</option><option value="lan">{{t('scope.lan')}}</option><option value="wan">{{t('scope.wan')}}</option></select>
<input v-model="addr.url" type="url" placeholder="https://…" :aria-label="t('field.addressUrl')">
<button type="button" class="icon-btn" :disabled="cardAddresses.length<=1" :title="t('field.removeAddress')" :aria-label="t('field.removeAddress')" @click="removeCardAddress(idx)"><AppIcon name="close" :size="14"/></button>
</div>
<div class="form-row"><button type="button" class="btn btn-secondary btn-sm" @click="addCardAddress"><span class="add-chip"><AppIcon name="plus" :size="11"/></span>{{t('field.addAddress')}}</button></div>
</template>
<label v-if="cardKind!=='micro_app'" class="field"><span>{{t('field.description')}}</span><textarea v-model="cardDescription" maxlength="500" rows="2" :placeholder="t('placeholder.description')"></textarea></label>
<label v-if="cardKind!=='micro_app'" class="field"><span>{{t('field.note')}}</span><textarea v-model="cardNote" maxlength="500" rows="2" :placeholder="t('placeholder.note')"></textarea></label>
<template v-if="cardKind!=='micro_app'">
<label class="field"><span>{{t('field.icon')}}</span>
<div class="icon-field">
<span class="icon-preview" :class="{ 'has-upload': isUploadIcon(cardIcon) }"><img v-if="iconSrc(cardIcon)&&!failedIcons.has(iconSrc(cardIcon))" :src="iconSrc(cardIcon)" alt="" @error="markIconFailed(iconSrc(cardIcon))"><template v-else>{{iconFallback(cardIcon)}}</template></span>
<input v-model="cardIcon" maxlength="512" :placeholder="t('placeholder.icon')">
<button type="button" class="btn btn-secondary btn-sm" @click="iconPickerOpen=true">{{t('field.pickIcon')}}</button>
</div>
</label>
<label class="check-field"><input v-model="cardPublic" type="checkbox"><span>{{t('field.publicCard')}}</span></label>
</template>
<label class="field"><span>{{t('field.cardSize')}}</span><select v-model="cardSize"><option value="1x1">1 × 1</option><option value="2x1">2 × 1</option><option value="1x2">1 × 2</option><option value="2x2">2 × 2</option><option value="2x4">2 × 4</option><option value="full">{{t('field.sizeFull')}}</option></select></label>
</template>
<div class="dialog-actions"><button class="btn btn-primary" :disabled="busy">{{busy?t('dialog.processing'):loginMode?(bootstrapMode?t('dialog.bootstrapSubmit'):t('dialog.login')):showGroup?t('dialog.groupSubmit'):editingCard?t('dialog.saveChanges'):t('dialog.addCardSubmit')}}</button></div>
</form></div>
</div>
</template>
