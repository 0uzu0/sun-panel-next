
export interface CardAddress { label:string; scope:string; url:string }
export interface Card { id:number; group_id:number; title:string; url:string; url_lan:string; url_wan:string; description:string; note:string; icon:string; kind:string; size:string; sort_order:number; is_public:boolean; addresses?:CardAddress[] }
export interface Group { id:number; dashboard_id:number; title:string; sort_order:number; cards:Card[] }
export interface Dashboard { id:number; name:string; groups:Group[] }
export interface CardInput { title:string; url:string; url_lan?:string; url_wan?:string; description:string; note?:string; icon:string; kind:'link'|'note'|'docker'; size:'1x1'|'2x1'|'1x2'|'2x2'|'2x4'|'full'; is_public:boolean; addresses?:CardAddress[] }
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
  docker_integration_disabled:'Docker 集成未开启，请先在系统设置中启用',
  docker_engine_unavailable:'无法连接 Docker 引擎，请确认已挂载 /var/run/docker.sock 且容器有权访问',
  docker_engine_invalid_response:'Docker 返回了无法解析的数据',
  docker_action_failed:'Docker 容器操作失败',
  docker_logs_unavailable:'Docker 容器日志加载失败',
  docker_stats_unavailable:'Docker 容器资源信息加载失败',
  docker_images_unavailable:'Docker 镜像列表加载失败',
  docker_container_not_found:'未找到 Docker 容器',
  network_rules_load_failed:'加载网络规则失败',
  network_rules_save_failed:'保存网络规则失败'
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
  return new ApiError(messageForCode(code,r.status),r.status,code)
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
 platformDashboard:(id:number)=>request<unknown>('/micro-apps/'+id+'/platform/dashboard')
}
export interface AdminUser {id:number;email:string;display_name:string;status:string;roles:string[];created_at:string}
export interface AdminRole {id:number;code:string;name:string;description:string;permissions:string[]}
export interface DockerContainer {id:string;names:string[];image:string;state:string;status:string}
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
 dockerContainers:()=>request<DockerContainer[]>('/admin/docker/containers'),
 dockerImages:()=>request<Array<{id:string;repo_tags:string[];size:number;created:number}>>('/admin/docker/images'),
 dockerAction:(id:string,action:'start'|'stop'|'restart')=>request<void>('/admin/docker/containers/'+id+'/'+action,{method:'POST'}),
 dockerLogs:(id:string)=>request<string>('/admin/docker/containers/'+id+'/logs'),
 dockerStats:(id:string)=>request<Record<string,unknown>>('/admin/docker/containers/'+id+'/stats')
}

export interface TrustedSource {id:number;name:string;url:string;enabled:boolean;created_at:string}
export const trustedSourcesApi = {
 list:()=>request<TrustedSource[]>('/micro-app-sources')
}

export interface IconAsset { id:number; hash:string; url:string; name:string; size:number; mime_type:string; created_at:string }
export interface IconList { items:IconAsset[]; total:number; page:number; page_size:number }
export interface Appearance { site_title:string; wallpaper_type:'none'|'image'|'gradient'|string; wallpaper_url:string }
/** 外观设置：匿名可读，供导航页与分享页应用壁纸。 */
export const appearanceApi = {
  get:()=>request<Appearance>('/public/settings')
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
      return (body as {data:IconAsset}).data
    }finally{window.clearTimeout(timer)}
  },
  remove:(hashes:string[])=>request<{deleted:number}>('/icons',json('DELETE',{hashes}))
}

export interface ShareLink { id:number; token:string; url:string; scope:'group'|'card'; target_id:number; has_password:boolean; expires_at:string|null; created_at:string }
export interface ShareCard { title:string; url:string; url_lan?:string; url_wan?:string; icon:string; size:string; kind?:string }
export interface SharePayload { scope:string; group?:{title:string}; cards?:ShareCard[]; card?:ShareCard }
/** 分享链接：创建/列表/删除 + 匿名读取（匿名读取带密码时走查询参数）。 */
export const sharesApi = {
  create:(scope:'group'|'card',targetId:number,password:string,expiresInHours:number)=>request<ShareLink>('/shares',json('POST',{scope,target_id:targetId,password,expires_in_hours:expiresInHours})),
  list:()=>request<{items:ShareLink[]}>('/shares'),
  remove:(id:number)=>request<void>('/shares/'+id,{method:'DELETE'}),
  public:(token:string,password?:string)=>request<SharePayload>('/share/'+encodeURIComponent(token)+(password?'?password='+encodeURIComponent(password):''))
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
