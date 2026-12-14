
export interface Card { id:number; group_id:number; title:string; url:string; description:string; icon:string; kind:string; size:string; sort_order:number; is_public:boolean }
export interface Group { id:number; dashboard_id:number; title:string; sort_order:number; cards:Card[] }
export interface Dashboard { id:number; name:string; groups:Group[] }
export interface CardInput { title:string; url:string; description:string; icon:string; kind:'link'|'note'; size:'1x1'|'2x1'|'1x2'|'2x2'|'2x4'|'full'; is_public:boolean }
async function request<T>(path:string,init:RequestInit={}):Promise<T>{const r=await fetch('/api/v1'+path,{...init,credentials:'include',headers:{'Content-Type':'application/json',...(init.headers||{})}});if(!r.ok){const b=await r.json().catch(()=>({}));throw new Error(b.error||'请求失败')}if(r.status===204)return undefined as T;return (await r.json()).data as T}
const json=(method:string,body:unknown):RequestInit=>({method,body:JSON.stringify(body)})
export const api={
 me:()=>request<{id:number;email:string;display_name:string;roles:string[];permissions:string[]}>('/auth/me'),
 bootstrap:(token:string,email:string,display_name:string,password:string)=>request('/auth/bootstrap',json('POST',{token,email,display_name,password})),
 login:(email:string,password:string)=>request('/auth/login',json('POST',{email,password})),
 changePassword:(current_password:string,new_password:string)=>request<void>('/auth/password',json('POST',{current_password,new_password})),
 logout:()=>request<void>('/auth/logout',{method:'POST'}),
 dashboard:()=>request<Dashboard>('/dashboard'),
 publicDashboard:()=>request<{groups:Array<{title:string;cards:Array<{title:string;url:string;description:string;icon:string;size:string}>}>}>('/public/dashboard'),
 createGroup:(title:string)=>request('/dashboard/groups',json('POST',{title})),
 updateGroup:(id:number,title:string)=>request<void>('/dashboard/groups/'+id,json('PATCH',{title})),
 deleteGroup:(id:number)=>request<void>('/dashboard/groups/'+id,{method:'DELETE'}),
 reorderGroups:(ids:number[])=>request<void>('/dashboard/groups/order',json('PATCH',{ordered_ids:ids})),
 saveCard:(groupId:number,input:CardInput,id?:number)=>request<void|Card>(id?'/dashboard/cards/'+id:'/dashboard/groups/'+groupId+'/cards',json(id?'PATCH':'POST',input)),
 deleteCard:(id:number)=>request<void>('/dashboard/cards/'+id,{method:'DELETE'}),
 reorderCards:(groupId:number,ids:number[])=>request<void>('/dashboard/groups/'+groupId+'/cards/order',json('PATCH',{ordered_ids:ids})),
 apps:()=>request<AppEntry[]>('/apps'),
 installApp:(key:string)=>request('/apps/'+key+'/install',json('POST',{})),
 uninstallApp:(key:string)=>request<void>('/apps/'+key,{method:'DELETE'}),
 updateApp:(key:string,enabled:boolean)=>request<void>('/apps/'+key,json('PATCH',{enabled}))
}

export interface AppEntry {
  app: { key:string; name:string; description:string; icon:string; version:string; category:string; permissions:string[]; built_in:boolean };
  installed:boolean; enabled:boolean; config:Record<string,unknown>;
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

export interface MicroApp {id:number;key:string;name:string;version:string;description:string;sha256:string;enabled:boolean;installed:boolean;installation_enabled:boolean;created_at:string}
export const microAppsApi = {
 list:()=>request<MicroApp[]>('/micro-apps'),
 install:(id:number)=>request('/micro-apps/'+id+'/install',json('POST',{})),
 uninstall:(id:number)=>request<void>('/micro-apps/'+id,{method:'DELETE'}),
 toggle:(id:number,enabled:boolean)=>request<void>('/micro-apps/'+id,json('PATCH',{enabled}))
}
export interface AdminUser {id:number;email:string;display_name:string;status:string;roles:string[];created_at:string}
export interface AdminRole {id:number;code:string;name:string;description:string;permissions:string[]}
export interface DockerContainer {id:string;names:string[];image:string;state:string;status:string}
export const adminApi = {
 settings:()=>request<Record<string,boolean>>('/admin/settings'),
 updateSetting:(key:string,value:boolean)=>request('/admin/settings/'+key,json('PUT',{value})),
 users:()=>request<AdminUser[]>('/admin/users'),
 createUser:(data:{email:string;display_name:string;password:string;role_code:string})=>request('/admin/users',json('POST',data)),
 setUserStatus:(id:number,status:string)=>request<void>('/admin/users/'+id+'/status',json('PATCH',{status})),
 assignRole:(id:number,role_code:string)=>request<void>('/admin/users/'+id+'/role',json('PATCH',{role_code})),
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
 uploadMicroApp:async(file:File)=>{const data=new FormData();data.append('package',file);const r=await fetch('/api/v1/admin/micro-apps',{method:'POST',credentials:'include',body:data});if(!r.ok){const b=await r.json().catch(()=>({}));throw new Error(b.error||'上传失败')}return (await r.json()).data as MicroApp},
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
