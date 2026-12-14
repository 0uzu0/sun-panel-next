
export interface Card { id:number; group_id:number; title:string; url:string; description:string; icon:string; kind:string; size:string; sort_order:number }
export interface Group { id:number; dashboard_id:number; title:string; sort_order:number; cards:Card[] }
export interface Dashboard { id:number; name:string; groups:Group[] }
export interface CardInput { title:string; url:string; description:string; icon:string; kind:'link'|'note'; size:'1x1'|'2x1'|'1x2'|'2x2'|'2x4'|'full' }
async function request<T>(path:string,init:RequestInit={}):Promise<T>{const r=await fetch('/api/v1'+path,{...init,credentials:'include',headers:{'Content-Type':'application/json',...(init.headers||{})}});if(!r.ok){const b=await r.json().catch(()=>({}));throw new Error(b.error||'请求失败')}if(r.status===204)return undefined as T;return (await r.json()).data as T}
const json=(method:string,body:unknown):RequestInit=>({method,body:JSON.stringify(body)})
export const api={
 me:()=>request<{id:number;email:string;display_name:string}>('/auth/me'),
 login:(email:string,password:string)=>request('/auth/login',json('POST',{email,password})),
 logout:()=>request<void>('/auth/logout',{method:'POST'}),
 dashboard:()=>request<Dashboard>('/dashboard'),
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
  status:()=>request<{service:string;status:string;uptime:string;go_version:string;goroutines:number;memory_alloc_bytes:number;memory_sys_bytes:number;timestamp:string}>('/system/status')
}
