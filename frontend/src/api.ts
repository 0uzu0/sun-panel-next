
export interface CardAddress { label:string; scope:string; url:string }
export type CardSize='1x1'|'2x1'|'1x2'|'2x2'|'2x4'|'full'
export type MonitorWidgetId='cpu'|'memory'|'disk'
export interface MonitorWidget { id:MonitorWidgetId; size:CardSize }
export interface Card { id:number; group_id:number; title:string; url:string; url_lan:string; url_wan:string; description:string; note:string; icon:string; kind:string; size:CardSize; micro_app_id?:number; sort_order:number; is_public:boolean; addresses?:CardAddress[]; lucky_rule_id?:string; lucky_missing?:boolean; lucky_synced_at?:string }
export interface Group { id:number; dashboard_id:number; title:string; sort_order:number; cards:Card[] }
export interface Dashboard { id:number; name:string; groups:Group[]; monitor_widgets?:MonitorWidget[] }
export interface CardInput { title:string; url:string; url_lan?:string; url_wan?:string; description:string; note?:string; icon:string; kind:'link'|'note'|'micro_app'; size:CardSize; micro_app_id?:number; is_public:boolean; addresses?:CardAddress[] }
const API_BASE='/api/v1'
const DEFAULT_TIMEOUT_MS=20000
const UPLOAD_TIMEOUT_MS=120000
/** 后端 RequestBodyLimit(12<<20)；超限时后端只会返回 400，因此在浏览器侧先拦截。 */
const MAX_UPLOAD_BYTES=12*1024*1024

export class ApiError extends Error {
  readonly status:number
  readonly code:string
  constructor(message:string,status:number,code=''){super(message);this.name='ApiError';this.status=status;this.code=code}
}

const ERROR_MESSAGES:Record<string,string>={
  unauthorized:'登录已过期，请重新登录',
  invalid_credentials:'邮箱或密码错误',
  invalid_bootstrap_token:'Bootstrap Token 无效',
  current_password_invalid:'当前密码不正确',
  invalid_password:'密码不符合要求',
  permission_denied:'当前账户权限不足',
  login_rate_limited:'尝试过于频繁，请稍后再试',
  cross_origin_request:'请求被同源校验拦截',
  public_access_disabled:'公开访问已关闭',
  invalid_url:'网址无效，仅支持 http/https 链接',
  setting_not_found:'未知的系统设置项',
  invalid_setting_value:'设置值无效',
  invalid_pagination:'分页参数无效',
  rate_limited:'请求过于频繁，请稍后再试',
  audit_failed:'操作记录写入失败，本次操作未生效',
  network_rules_load_failed:'加载网络规则失败',
  network_rules_save_failed:'保存网络规则失败',
  svg_invalid:'SVG 图标内容不安全或已损坏',
  unsupported_icon_type:'仅支持 PNG、JPEG、WebP、GIF、ICO 或 SVG 图标',
  icon_too_large:'图标不能超过 512 KB',
  invalid_icon_upload:'图标上传失败',
  icon_forbidden:'只能删除自己上传的图标',
  wallpaper_too_large:'壁纸不能超过 8 MB',
  unsupported_wallpaper_type:'壁纸仅支持 PNG、JPEG 或 WebP 图片',
  invalid_wallpaper_upload:'壁纸上传失败',
  wallpaper_not_found:'壁纸不存在',
  wallpaper_storage_unavailable:'壁纸存储不可用',
  lucky_disabled:'Lucky 同步未启用',
  lucky_config_incomplete:'Lucky 配置不完整，请填写后台地址和 OpenToken',
  lucky_config_changed:'Lucky 配置已变更，请重新同步',
  lucky_api_failed:'Lucky API 请求失败，请检查后台地址与 OpenToken',
  invalid_lucky_base_url:'Lucky 后台地址需以 http:// 或 https:// 开头',
  lucky_config_load_failed:'加载 Lucky 配置失败',
  lucky_config_save_failed:'保存 Lucky 配置失败',
  lucky_sync_failed:'Lucky 同步失败',
  lucky_cards_load_failed:'加载失效卡片失败',
  lucky_card_delete_failed:'删除失效卡片失败',
  package_must_be_zip:'仅支持 ZIP 格式的微应用包',
  invalid_zip_mime:'文件内容不是有效的 ZIP 包',
  invalid_package_upload:'微应用包上传失败',
  invalid_micro_app_package:'微应用包无效，请确认 ZIP 路径使用 / 分隔且根目录包含 manifest.json',
  invalid_micro_app_manifest:'微应用清单无效，请检查 manifest.json',
  micro_app_upload_disabled:'微应用上传已关闭',
  micro_app_version_exists:'该微应用版本已存在，请递增版本号后重新上传',
  micro_app_not_found:'微应用不存在或已下架',
  micro_app_not_installed:'微应用尚未安装或已停用，请在首页「添加应用」中启用',
  micro_app_permission_denied:'微应用未申请该权限',
  micro_app_install_failed:'微应用安装失败',
  micro_app_uninstall_failed:'微应用卸载失败',
  micro_app_update_failed:'微应用更新失败',
  micro_app_delete_failed:'删除微应用失败',
  micro_app_save_failed:'保存微应用失败',
  micro_app_still_installed:'仍有用户在使用该微应用，无法删除',
  micro_app_check_failed:'微应用校验失败',
  micro_apps_load_failed:'加载微应用失败',
  micro_app_data_load_failed:'加载微应用数据失败',
  micro_app_data_save_failed:'保存微应用数据失败',
  micro_app_data_delete_failed:'删除微应用数据失败',
  micro_app_data_not_found:'微应用数据不存在',
  micro_app_data_limit:'微应用数据条数已达上限',
  micro_app_data_too_large:'微应用数据超过大小限制',
  micro_app_settings_save_failed:'保存微应用设置失败',
  invalid_micro_app_id:'微应用编号无效',
  micro_app_network_domain_denied:'目标地址不在该微应用声明的网络白名单内',
  micro_app_network_request_failed:'微应用网络请求失败',
  micro_app_network_response_too_large:'微应用网络响应超过 1 MB 限制',
  micro_app_network_bad_response:'微应用网络响应解析失败'
}
const MACHINE_CODE=/^[a-z0-9_.:-]+$/
function messageForCode(code:string,status:number):string{
  const mapped=ERROR_MESSAGES[code]
  if(mapped)return mapped
  if(status===413)return '上传内容超过大小限制'
  if(status===429)return '请求过于频繁，请稍后再试'
  if(status>=500)return '服务端错误，请稍后重试'
  return code&&MACHINE_CODE.test(code)?'请求失败（'+code+'）':'请求失败'
}
/** 把任意抛出值转换成可展示的中文提示（网络错误、超时、后端错误码）。 */
export function describeError(e:unknown):string{
  if(e instanceof ApiError)return e.message
  if(e instanceof DOMException&&e.name==='AbortError')return '请求超时，请稍后重试'
  if(e instanceof TypeError&&/fetch/i.test(e.message))return '网络连接失败，请检查后端服务是否可达'
  if(e instanceof Error&&e.message)return e.message
  return '操作失败'
}
export function isAuthError(e:unknown):boolean{return e instanceof ApiError&&e.status===401}
async function readJson(r:Response):Promise<unknown>{
  const text=await r.text()
  if(!text)return undefined
  try{return JSON.parse(text)}catch{return undefined}
}
function errorFrom(r:Response,body:unknown):ApiError{
  const code=body&&typeof body==='object'&&'error' in body?String((body as {error:unknown}).error):''
  const detail=body&&typeof body==='object'&&'message' in body?String((body as {message:unknown}).message):''
  const message=messageForCode(code,r.status)
  return new ApiError(code==='invalid_micro_app_package'&&detail?`${message}（${detail}）`:message,r.status,code)
}
async function request<T>(path:string,init:RequestInit={},timeoutMs=DEFAULT_TIMEOUT_MS):Promise<T>{
  const controller=new AbortController()
  const timer=window.setTimeout(()=>controller.abort(),timeoutMs)
  const external=init.signal
  const forward=()=>controller.abort()
  if(external){if(external.aborted)controller.abort();else external.addEventListener('abort',forward,{once:true})}
  try{
    const r=await fetch(API_BASE+path,{...init,credentials:'include',signal:controller.signal,headers:{Accept:'application/json','Content-Type':'application/json',...(init.headers||{})}})
    const body=await readJson(r)
    if(!r.ok)throw errorFrom(r,body)
    if(r.status===204||body===undefined)return undefined as T
    return (body&&typeof body==='object'&&'data' in body?(body as {data:T}).data:body) as T
  }finally{
    window.clearTimeout(timer)
    external?.removeEventListener('abort',forward)
  }
}
const json=(method:string,body:unknown):RequestInit=>({method,body:JSON.stringify(body)})
export const api={
 me:()=>request<{id:number;email:string;display_name:string;roles:string[];permissions:string[]}>('/auth/me'),
 bootstrap:(token:string,email:string,display_name:string,password:string)=>request('/auth/bootstrap',json('POST',{token,email,display_name,password})),
 login:(email:string,password:string)=>request('/auth/login',json('POST',{email,password})),
 changePassword:(current_password:string,new_password:string)=>request<void>('/auth/password',json('POST',{current_password,new_password})),
 logout:()=>request<void>('/auth/logout',{method:'POST'}),
 dashboard:()=>request<Dashboard>('/dashboard'),
 publicDashboard:()=>request<{groups:Array<{title:string;cards:Array<{title:string;url:string;description:string;icon:string;size:string;kind?:string}>}>}>('/public/dashboard'),
 createGroup:(title:string)=>request('/dashboard/groups',json('POST',{title})),
 updateGroup:(id:number,title:string)=>request<void>('/dashboard/groups/'+id,json('PATCH',{title})),
 deleteGroup:(id:number)=>request<void>('/dashboard/groups/'+id,{method:'DELETE'}),
 reorderGroups:(ids:number[])=>request<void>('/dashboard/groups/order',json('PATCH',{ordered_ids:ids})),
 saveCard:(groupId:number,input:CardInput,id?:number)=>request<void|Card>(id?'/dashboard/cards/'+id:'/dashboard/groups/'+groupId+'/cards',json(id?'PATCH':'POST',input)),
 deleteCard:(id:number)=>request<void>('/dashboard/cards/'+id,{method:'DELETE'}),
 reorderCards:(groupId:number,ids:number[])=>request<void>('/dashboard/groups/'+groupId+'/cards/order',json('PATCH',{ordered_ids:ids})),
 moveCard:(cardId:number,groupId:number,position:number)=>request<void>('/dashboard/cards/'+cardId+'/move',json('PATCH',{group_id:groupId,position})),
 saveMonitorLayout:(widgets:MonitorWidget[])=>request<{monitor_widgets:MonitorWidget[]}>('/dashboard/monitor-layout',json('PATCH',{widgets})),
 apps:()=>request<AppEntry[]>('/apps'),
 installApp:(key:string)=>request('/apps/'+key+'/install',json('POST',{})),
 uninstallApp:(key:string)=>request<void>('/apps/'+key,{method:'DELETE'}),
 updateApp:(key:string,enabled:boolean)=>request<void>('/apps/'+key,json('PATCH',{enabled}))
}

export interface AppEntry {
  app: { key:string; name:string; description:string; icon:string; version:string; category:string; permissions:string[]; built_in:boolean };
  installed:boolean; enabled:boolean; config:Record<string,unknown>;
}

export interface NetworkRule { id?:number; pattern:string; target_scope:string; enabled:boolean; sort_order?:number }
export const networkRulesApi = {
  list:()=>request<NetworkRule[]>('/network-rules'),
  save:(rules:Array<{pattern:string;target_scope:string;enabled:boolean}>)=>request<NetworkRule[]>('/network-rules',json('PUT',{rules}))
}

export interface QuickNote { id:number; title:string; content:string; created_at:string; updated_at:string }
export const notesApi = {
  list:()=>request<QuickNote[]>('/quick-notes'),
  create:(title:string,content:string)=>request<QuickNote>('/quick-notes',json('POST',{title,content})),
  remove:(id:number)=>request<void>('/quick-notes/'+id,{method:'DELETE'})
}
export const systemApi = {
  status:()=>request<{service:string;status:string;uptime:string;go_version:string;goroutines:number;memory_alloc_bytes:number;memory_sys_bytes:number;host_metrics?:{cpu_count:number;load_average:number[];uptime_seconds:number;memory_total_bytes:number;memory_available_bytes:number;disk_total_bytes:number;disk_available_bytes:number;network_rx_bytes:number;network_tx_bytes:number};timestamp:string}>('/system/status')
}

export interface MicroAppSettingSpec {key:string;label:string;type:'string'|'number'|'boolean'|'select';default?:unknown;options?:string[]}
export interface MicroApp {id:number;key:string;name:string;version:string;description:string;sha256:string;enabled:boolean;installed:boolean;installation_enabled:boolean;created_at:string;size?:string;entry?:string;icon?:string;author?:string;homepage?:string;permissions?:string[];manifest_version?:number;forms?:string[];sizes?:string[];settings?:MicroAppSettingSpec[];settings_values?:Record<string,unknown>}
export interface QuickNoteRow {id?:number;title:string;content:string;created_at?:string;updated_at?:string}
export const microAppsApi = {
 list:()=>request<MicroApp[]>('/micro-apps'),
 install:(id:number)=>request('/micro-apps/'+id+'/install',json('POST',{})),
 uninstall:(id:number)=>request<void>('/micro-apps/'+id,{method:'DELETE'}),
 toggle:(id:number,enabled:boolean)=>request<void>('/micro-apps/'+id,json('PATCH',{enabled})),
 data:(id:number)=>request<Record<string,unknown>>('/micro-apps/'+id+'/data'),
 setData:(id:number,key:string,value:unknown)=>request('/micro-apps/'+id+'/data/'+encodeURIComponent(key),json('PUT',{value})),
 removeData:(id:number,key:string)=>request<void>('/micro-apps/'+id+'/data/'+encodeURIComponent(key),{method:'DELETE'}),
 settings:(id:number)=>request<{schema:MicroAppSettingSpec[];values:Record<string,unknown>}>('/micro-apps/'+id+'/settings'),
 updateSettings:(id:number,values:Record<string,unknown>)=>request<{values:Record<string,unknown>}>('/micro-apps/'+id+'/settings',json('PUT',{values})),
 platformNotes:(id:number)=>request<QuickNoteRow[]>('/micro-apps/'+id+'/platform/notes'),
 platformDashboard:(id:number)=>request<unknown>('/micro-apps/'+id+'/platform/dashboard'),
 networkFetch:(id:number,url:string,method:string,headers:Record<string,string>,body:string)=>request<{status:number;headers:Record<string,string>;body:string}>('/micro-apps/'+id+'/network',json('POST',{url,method,headers,body}),30000)
}
export interface AdminUser {id:number;email:string;display_name:string;status:string;roles:string[];created_at:string}
export interface AdminRole {id:number;code:string;name:string;description:string;permissions:string[]}
export type SettingValue=boolean|string
export const adminApi = {
 settings:()=>request<Record<string,SettingValue>>('/admin/settings'),
 updateSetting:(key:string,value:SettingValue)=>request('/admin/settings/'+key,json('PUT',{value})),
 users:()=>request<AdminUser[]>('/admin/users'),
 createUser:(data:{email:string;display_name:string;password:string;role_code:string})=>request('/admin/users',json('POST',data)),
 setUserStatus:(id:number,status:string)=>request<void>('/admin/users/'+id+'/status',json('PATCH',{status})),
 assignRole:(id:number,role_code:string)=>request<void>('/admin/users/'+id+'/role',json('PATCH',{role_code})),
 resetUserPassword:(id:number,password:string)=>request<void>('/admin/users/'+id+'/password',json('PUT',{password})),
 roles:()=>request<AdminRole[]>('/admin/roles'),
 createRole:(data:{code:string;name:string;description:string;permissions:string[]})=>request('/admin/roles',json('POST',data)),
 setRolePermissions:(id:number,permissions:string[])=>request<void>('/admin/roles/'+id+'/permissions',json('PUT',{permissions})),
 microApps:()=>request<MicroApp[]>('/admin/micro-apps'),
 sources:()=>request<TrustedSource[]>('/admin/micro-app-sources'),
 createSource:(name:string,url:string)=>request<TrustedSource>('/admin/micro-app-sources',json('POST',{name,url})),
 deleteSource:(id:number)=>request<void>('/admin/micro-app-sources/'+id,{method:'DELETE'}),
 userSessions:(id:number)=>request<Array<{id:number;created_at:string;expires_at:string;revoked_at:string|null}>>('/admin/users/'+id+'/sessions'),
 revokeSession:(id:number)=>request<void>('/admin/sessions/'+id,{method:'DELETE'}),
 deleteRole:(id:number)=>request<void>('/admin/roles/'+id,{method:'DELETE'}),
 deleteMicroApp:(id:number)=>request<void>('/admin/micro-apps/'+id,{method:'DELETE'}),
 updateMicroApp:(id:number,enabled:boolean)=>request<void>('/admin/micro-apps/'+id,json('PATCH',{enabled})),
 uploadMicroApp:async(file:File)=>{
  if(file.size>MAX_UPLOAD_BYTES)throw new ApiError('安装包不能超过 12 MB',413,'request_body_too_large')
  const controller=new AbortController()
  const timer=window.setTimeout(()=>controller.abort(),UPLOAD_TIMEOUT_MS)
  try{
   const data=new FormData();data.append('package',file)
   const r=await fetch(API_BASE+'/admin/micro-apps',{method:'POST',credentials:'include',body:data,signal:controller.signal})
   const body=await readJson(r)
   if(!r.ok)throw errorFrom(r,body)
   return (body as {data:MicroApp}).data
  }finally{window.clearTimeout(timer)}
 },
}

export interface TrustedSource {id:number;name:string;url:string;enabled:boolean;created_at:string}
export const trustedSourcesApi = {
 list:()=>request<TrustedSource[]>('/micro-app-sources')
}

export interface LuckyConfig { enabled:boolean; auto_sync:boolean; auto_sync_interval_minutes:number; base_url:string; open_token:string; default_group_id:number; deleted_rule_ids:string[]; last_sync_at:string|null }
export interface LuckyConfigInput { enabled?:boolean; auto_sync?:boolean; auto_sync_interval_minutes?:number; base_url?:string; open_token?:string; default_group_id?:number }
export interface LuckySyncResult { created:number; updated:number; marked_missing:number; skipped:number; errors:string[] }
export interface LuckyMissingCard { id:number; title:string; rule_id:string }
/** Lucky 反代规则同步：配置、手动同步与失效卡片清理，仅管理员可用。 */
export const luckyApi = {
  config:()=>request<LuckyConfig>('/admin/lucky/config'),
  updateConfig:(data:LuckyConfigInput)=>request<LuckyConfig>('/admin/lucky/config',json('PATCH',data)),
  sync:(restore_skipped=false)=>request<LuckySyncResult>('/admin/lucky/sync',json('POST',{restore_skipped})),
  missingCards:()=>request<LuckyMissingCard[]>('/admin/lucky/missing-cards'),
  deleteMissing:(ids:number[])=>request<{deleted:number}>('/admin/lucky/missing-cards',json('DELETE',{ids}))
}

export interface IconAsset { id:number; hash:string; url:string; name:string; size:number; mime_type:string; created_at:string }
export interface IconList { items:IconAsset[]; total:number; page:number; page_size:number }
export interface IconUploaded { hash:string; url:string; name:string; size:number }
export interface Appearance { site_title:string; site_logo_url:string; show_site_logo:string; show_site_title:string; wallpaper_type:'none'|'image'|'gradient'|string; wallpaper_url:string; wallpaper_scrim:string }
/** 外观设置：匿名可读，供工作台应用壁纸。 */
export const appearanceApi = {
  get:()=>request<Appearance>('/public/settings')
}
export interface WallpaperItem { name:string; url:string; size:number; created_at:string }
/** 壁纸库：仅管理员可管理，上传走 multipart。 */
export const wallpapersApi = {
  list:()=>request<{items:WallpaperItem[]}>('/admin/wallpapers'),
  upload:async(file:File)=>{
    if(file.size>8*1024*1024)throw new ApiError('壁纸不能超过 8 MB',413,'wallpaper_too_large')
    const controller=new AbortController()
    const timer=window.setTimeout(()=>controller.abort(),UPLOAD_TIMEOUT_MS)
    try{
      const data=new FormData();data.append('file',file)
      const r=await fetch(API_BASE+'/admin/wallpapers',{method:'POST',credentials:'include',body:data,signal:controller.signal})
      const body=await readJson(r)
      if(!r.ok)throw errorFrom(r,body)
      return body as WallpaperItem
    }finally{window.clearTimeout(timer)}
  },
  remove:(name:string)=>request<{deleted:number}>('/admin/wallpapers/'+encodeURIComponent(name),{method:'DELETE'})
}
/** 图标库：上传/浏览/删除。上传走 multipart，不能复用 JSON 请求封装。 */
export const iconsApi = {
  list:(page=1,pageSize=60,q='')=>request<IconList>('/icons?page='+page+'&page_size='+pageSize+(q?'&q='+encodeURIComponent(q):'')),
  upload:async(file:File)=>{
    if(file.size>512*1024)throw new ApiError('图标不能超过 512 KB',413,'icon_too_large')
    const controller=new AbortController()
    const timer=window.setTimeout(()=>controller.abort(),UPLOAD_TIMEOUT_MS)
    try{
      const data=new FormData();data.append('file',file)
      const r=await fetch(API_BASE+'/uploads/icons',{method:'POST',credentials:'include',body:data,signal:controller.signal})
      const body=await readJson(r)
      if(!r.ok)throw errorFrom(r,body)
      // 上传接口直接返回顶层 {hash,url,name,size}，没有 data 包装。
      return body as IconUploaded
    }finally{window.clearTimeout(timer)}
  },
  remove:(hashes:string[])=>request<{deleted:number}>('/icons',json('DELETE',{hashes}))
}

export interface ImportResult { groups_created:number; cards_created:number; skipped:number; truncated?:boolean }
/** 导入接口直接返回统计对象（没有 data 包装），因此不复用 request<T> 的自动解包。 */
async function importPost(path:string,init:RequestInit):Promise<ImportResult>{
  const controller=new AbortController()
  const timer=window.setTimeout(()=>controller.abort(),UPLOAD_TIMEOUT_MS)
  try{
    const r=await fetch(API_BASE+path,{credentials:'include',...init,signal:controller.signal})
    const body=await readJson(r)
    if(!r.ok)throw errorFrom(r,body)
    const result=(body??{}) as Partial<ImportResult>
    return {groups_created:result.groups_created??0,cards_created:result.cards_created??0,skipped:result.skipped??0,truncated:result.truncated??false}
  }finally{window.clearTimeout(timer)}
}
/** 导入：浏览器书签 HTML（multipart 字段 file）与旧版 Sun-Panel V1 数据（原始 JSON）。 */
export const importApi = {
  bookmarks:(file:File)=>{
    if(file.size>MAX_UPLOAD_BYTES)throw new ApiError('书签文件不能超过 12 MB',413,'request_body_too_large')
    const data=new FormData();data.append('file',file)
    return importPost('/import/bookmarks',{method:'POST',body:data})
  },
  v1:(payload:unknown)=>importPost('/import/v1',json('POST',payload))
}
