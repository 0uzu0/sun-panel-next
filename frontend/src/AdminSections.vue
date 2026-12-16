<script setup lang="ts">
import {onMounted,ref,watch} from 'vue'
import {api,adminApi,importApi,luckyApi,wallpapersApi,describeError,isAuthError,type AdminUser,type AdminRole,type ImportResult,type SettingValue,type WallpaperItem,type LuckyConfig,type LuckySyncResult,type LuckyMissingCard} from './api'
import AppIcon from './components/AppIcon.vue'
/** 系统管理的管理员分区：外层面板负责导航与外壳，这里只负责内容与数据。 */
const props=defineProps<{section:'settings'|'users'|'import'}>()
const emit=defineEmits<{appearanceChanged:[]}>()
const loading=ref(false),busy=ref(false),error=ref(''),notice=ref('')
const settings=ref<Record<string,SettingValue>>({}),users=ref<AdminUser[]>([]),roles=ref<AdminRole[]>([])
const wallpaperURLDraft=ref(''),siteTitleDraft=ref('Sun-Panel'),siteLogoDraft=ref('')
const wallpapers=ref<WallpaperItem[]>([]),wallpaperBusy=ref(false),wallpaperError=ref('')
const sessionUser=ref<AdminUser|null>(null),sessions=ref<Array<{id:number;created_at:string;expires_at:string;revoked_at:string|null}>>([])
const email=ref(''),displayName=ref(''),password=ref(''),roleCode=ref('user')
const roleName=ref(''),roleCodeNew=ref(''),rolePermissions=ref('dashboard.read,dashboard.write')
const lucky=ref<LuckyConfig|null>(null),luckyBusy=ref(false),luckyError=ref(''),luckyResult=ref<LuckySyncResult|null>(null),luckyMissing=ref<LuckyMissingCard[]>([])
const luckyDraft=ref({enabled:false,auto_sync:false,auto_sync_interval_minutes:60,base_url:'',open_token:'',default_group_id:0})
const luckyGroups=ref<Array<{id:number;title:string}>>([])
function applyLucky(c:LuckyConfig){lucky.value=c;luckyDraft.value={enabled:c.enabled,auto_sync:c.auto_sync,auto_sync_interval_minutes:c.auto_sync_interval_minutes,base_url:c.base_url,open_token:c.open_token,default_group_id:c.default_group_id}}
let refreshSeq=0
function fail(e:unknown){error.value=isAuthError(e)?'登录已过期，请重新登录':describeError(e)}
/** 统一写操作包装：串行化重复点击、清空旧提示、统一错误映射。 */
async function run(task:()=>Promise<void>):Promise<void>{if(busy.value)return;busy.value=true;error.value='';notice.value='';try{await task()}catch(e){fail(e)}finally{busy.value=false}}
/** 每个分区只拉取自己需要的数据，避免一次请求全部管理员接口。 */
async function refresh(){const seq=++refreshSeq;loading.value=true;error.value='';try{if(props.section==='settings'){const [nextSettings,nextWallpapers,nextLucky,nextMissing,nextDashboard]=await Promise.all([adminApi.settings(),wallpapersApi.list(),luckyApi.config(),luckyApi.missingCards(),api.dashboard()]);if(seq!==refreshSeq)return;settings.value=nextSettings;wallpapers.value=nextWallpapers.items;applyLucky(nextLucky);luckyMissing.value=nextMissing;luckyGroups.value=nextDashboard.groups.map(g=>({id:g.id,title:g.title}));wallpaperURLDraft.value=String(nextSettings.wallpaper_url||'');siteTitleDraft.value=String(nextSettings.site_title||'Sun-Panel');siteLogoDraft.value=String(nextSettings.site_logo_url||'')}else if(props.section==='users'){const [nextUsers,nextRoles]=await Promise.all([adminApi.users(),adminApi.roles()]);if(seq!==refreshSeq)return;users.value=nextUsers;roles.value=nextRoles}}catch(e){if(seq===refreshSeq)fail(e)}finally{if(seq===refreshSeq)loading.value=false}}
async function saveSetting(key:string,value:SettingValue){if(busy.value)return;busy.value=true;error.value='';notice.value='';try{await adminApi.updateSetting(key,value);settings.value[key]=value;notice.value='设置已保存';if(key.startsWith('wallpaper_')||key==='site_title'||key==='site_logo_url'||key==='show_site_logo'||key==='show_site_title')emit('appearanceChanged')}catch(e){fail(e);settings.value={...settings.value}}finally{busy.value=false}}
/** 壁纸文件上传后直接写入设置并启用图片模式，避免再手动填地址。 */
async function uploadWallpaper(event:Event){
  const input=event.target as HTMLInputElement,file=input.files?.[0];if(!file||wallpaperBusy.value)return
  wallpaperBusy.value=true;wallpaperError.value=''
  try{const item=await wallpapersApi.upload(file);wallpapers.value=[item,...wallpapers.value];await saveSetting('wallpaper_type','image');await saveSetting('wallpaper_url',item.url);wallpaperURLDraft.value=item.url;notice.value='壁纸已上传并启用'}catch(e){wallpaperError.value=describeError(e)}finally{wallpaperBusy.value=false;input.value=''}
}
async function removeWallpaper(item:WallpaperItem){
  if(wallpaperBusy.value)return
  wallpaperBusy.value=true;wallpaperError.value=''
  try{await wallpapersApi.remove(item.name);wallpapers.value=wallpapers.value.filter(x=>x.name!==item.name);if(String(settings.value.wallpaper_url||'')===item.url)await saveSetting('wallpaper_url','');notice.value='壁纸已删除'}catch(e){wallpaperError.value=describeError(e)}finally{wallpaperBusy.value=false}
}
async function useWallpaper(item:WallpaperItem){
  await saveSetting('wallpaper_type','image');await saveSetting('wallpaper_url',item.url);wallpaperURLDraft.value=item.url
}
function luckyFail(e:unknown){luckyError.value=describeError(e)}
async function saveLucky(){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';luckyResult.value=null;try{const saved=await luckyApi.updateConfig({...luckyDraft.value});applyLucky(saved);notice.value='Lucky 配置已保存'}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
async function syncLucky(restore=false){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';luckyResult.value=null;try{luckyResult.value=await luckyApi.sync(restore);applyLucky(await luckyApi.config());luckyMissing.value=await luckyApi.missingCards();emit('appearanceChanged');notice.value='Lucky 同步完成'}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
async function removeMissing(card:LuckyMissingCard){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';try{await luckyApi.deleteMissing([card.id]);luckyMissing.value=luckyMissing.value.filter(x=>x.id!==card.id);emit('appearanceChanged');notice.value='失效卡片已删除'}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
function formatTime(raw:string|null){if(!raw)return '从未';const d=new Date(raw);return isNaN(d.getTime())?raw:d.toLocaleString()}
async function addUser(){return run(async()=>{await adminApi.createUser({email:email.value,display_name:displayName.value,password:password.value,role_code:roleCode.value});email.value='';displayName.value='';password.value='';await refresh();notice.value='用户已创建'})}
function setStatus(u:AdminUser){return run(async()=>{await adminApi.setUserStatus(u.id,u.status==='active'?'disabled':'active');await refresh()})}
function assignRole(u:AdminUser,code:string){return run(async()=>{await adminApi.assignRole(u.id,code);await refresh()})}
function resetPassword(u:AdminUser){
  const next=prompt('为 '+u.display_name+' 设置新密码（至少 12 位）')
  if(next===null)return
  const value=next.trim()
  if(value.length<12){error.value='新密码至少需要 12 位';return}
  if(!confirm('确认重置 '+u.display_name+' 的密码？该账号的所有登录会话会立即失效。'))return
  return run(async()=>{await adminApi.resetUserPassword(u.id,value);notice.value='密码已重置，该账号的会话已全部失效';await refresh()})
}
async function addRole(){return run(async()=>{await adminApi.createRole({code:roleCodeNew.value,name:roleName.value,description:'自定义角色',permissions:rolePermissions.value.split(',').map(x=>x.trim()).filter(Boolean)});roleCodeNew.value='';roleName.value='';await refresh()})}
async function viewSessions(u:AdminUser){sessionUser.value=u;sessions.value=[];await run(async()=>{sessions.value=await adminApi.userSessions(u.id)})}
function revokeSession(id:number){return run(async()=>{await adminApi.revokeSession(id);if(sessionUser.value)sessions.value=await adminApi.userSessions(sessionUser.value.id)})}
async function editRolePermissions(r:AdminRole){const raw=prompt('输入权限代码，使用逗号分隔',r.permissions.join(','));if(raw===null)return;return run(async()=>{await adminApi.setRolePermissions(r.id,raw.split(',').map(x=>x.trim()).filter(Boolean));await refresh()})}
function deleteRole(r:AdminRole){if(!confirm('删除角色 '+r.code+'？'))return;return run(async()=>{await adminApi.deleteRole(r.id);await refresh()})}
const importBusy=ref(false),importResult=ref<ImportResult|null>(null),importJSON=ref('')
function describeImport(r:ImportResult){return '新建分组 '+r.groups_created+' 个、卡片 '+r.cards_created+' 张'+(r.skipped?'，跳过 '+r.skipped+' 项':'')+(r.truncated?'（达到上限，部分内容未导入）':'')}
async function importBookmarks(event:Event){const input=event.target as HTMLInputElement;const file=input.files?.[0];if(!file||importBusy.value)return;importBusy.value=true;error.value='';notice.value='';importResult.value=null;try{importResult.value=await importApi.bookmarks(file);notice.value='书签导入完成：'+describeImport(importResult.value)}catch(e){fail(e)}finally{importBusy.value=false;input.value=''}}
async function importV1(){const text=importJSON.value.trim();if(!text||importBusy.value)return;importBusy.value=true;error.value='';notice.value='';importResult.value=null;try{let payload:unknown;try{payload=JSON.parse(text)}catch{throw new Error('JSON 格式不正确，请检查粘贴内容')}importResult.value=await importApi.v1(payload);notice.value='V1 数据导入完成：'+describeImport(importResult.value)}catch(e){fail(e)}finally{importBusy.value=false}}
onMounted(()=>{void refresh()})
/** 切换分区时按需重新加载该分区数据。 */
watch(()=>props.section,()=>{error.value='';notice.value='';void refresh()})
</script>
<template>
<div class="admin-sections">
  <p v-if="error" class="alert alert-error">{{error}}</p>
  <p v-if="notice" class="alert alert-info">{{notice}}</p>
  <p v-if="loading" class="hint">正在加载…</p>

  <section v-if="props.section==='settings'" class="admin-section">
    <h3 class="section-title">系统开关</h3>
    <label v-for="item in [{key:'public_access_enabled',label:'公开访问',hint:'访客仅能访问明确标记为公开的导航卡片'},{key:'micro_app_upload_enabled',label:'微应用上传',hint:'允许管理员上传经过校验的静态 ZIP 包'}]" :key="item.key" class="setting-row">
      <span>{{item.label}}<small>{{item.hint}}</small></span>
      <div class="setting-control"><input type="checkbox" :checked="!!settings[item.key]" :disabled="busy" @change="saveSetting(item.key,($event.target as HTMLInputElement).checked)"></div>
    </label>

    <h3 class="section-title">外观与壁纸</h3>
    <div class="setting-row">
      <span>站点标题<small>显示在首页与公开页顶部，留空恢复 Sun-Panel，最多 40 个字符</small></span>
      <div class="setting-control">
        <input v-model="siteTitleDraft" :disabled="busy" maxlength="40" placeholder="Sun-Panel" aria-label="站点标题">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||(siteTitleDraft.trim()||'Sun-Panel')===String(settings.site_title||'Sun-Panel')" @click="saveSetting('site_title',siteTitleDraft.trim())">保存标题</button>
      </div>
    </div>
    <div class="setting-row">
      <span>站点 Logo<small>显示在首页与公开页标题左侧，留空只显示文字；支持同源上传地址或 https 链接</small></span>
      <div class="setting-control">
        <input v-model="siteLogoDraft" :disabled="busy" maxlength="2048" placeholder="https://example.com/logo.png" aria-label="站点 Logo">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||siteLogoDraft.trim()===String(settings.site_logo_url||'')" @click="saveSetting('site_logo_url',siteLogoDraft.trim())">保存 Logo</button>
      </div>
    </div>
    <label class="setting-row"><span>显示 Logo<small>关闭后标题栏不显示站点 Logo</small></span><div class="setting-control"><input type="checkbox" :checked="settings.show_site_logo!=='false'" :disabled="busy" @change="saveSetting('show_site_logo',($event.target as HTMLInputElement).checked)"></div></label>
    <label class="setting-row"><span>显示站点标题<small>关闭后标题栏只显示 Logo 与时钟</small></span><div class="setting-control"><input type="checkbox" :checked="settings.show_site_title!=='false'" :disabled="busy" @change="saveSetting('show_site_title',($event.target as HTMLInputElement).checked)"></div></label>
    <label class="setting-row"><span>壁纸类型<small>图片使用 HTTPS 链接或同源地址；渐变使用内置预设，加载不改动文件系统</small></span><div class="setting-control"><select :value="String(settings.wallpaper_type||'none')" :disabled="busy" @change="saveSetting('wallpaper_type',($event.target as HTMLSelectElement).value)"><option value="none">无</option><option value="gradient">渐变预设</option><option value="image">图片</option></select></div></label>
    <div class="setting-row">
      <span>壁纸地址<small>图片填 https://… 地址；渐变填 aurora / sunset / ocean / forest</small></span>
      <div class="setting-control">
        <input v-model="wallpaperURLDraft" :disabled="busy" placeholder="https://example.com/wallpaper.jpg 或 aurora" aria-label="壁纸地址">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||wallpaperURLDraft===String(settings.wallpaper_url||'')" @click="saveSetting('wallpaper_url',wallpaperURLDraft.trim())">保存地址</button>
      </div>
    </div>
    <div class="setting-row">
      <span>上传壁纸<small>支持 PNG / JPG / WebP，最大 8MB；上传后自动设为当前壁纸</small></span>
      <div class="setting-control"><input type="file" accept="image/png,image/jpeg,image/webp" :disabled="wallpaperBusy" aria-label="上传壁纸" @change="uploadWallpaper"><span class="hint">{{wallpaperBusy?'处理中…':'选择文件后自动上传'}}</span></div>
    </div>
    <p v-if="wallpaperError" class="alert alert-error">{{wallpaperError}}</p>
    <ul v-if="wallpapers.length" class="list">
      <li v-for="item in wallpapers" :key="item.name" class="list-row">
        <span class="meta"><strong>{{item.name.slice(0,12)}}…</strong><small>{{(item.size/1024).toFixed(0)}} KB</small></span>
        <span class="list-actions"><button type="button" class="btn btn-secondary btn-sm" :disabled="busy||wallpaperBusy" @click="useWallpaper(item)">设为壁纸</button><button type="button" class="btn btn-danger btn-sm" :disabled="wallpaperBusy" @click="removeWallpaper(item)">删除</button></span>
      </li>
    </ul>
    <label class="setting-row"><span>壁纸遮罩<small>0–80%，数值越大壁纸越暗，文字越清晰</small></span><div class="setting-control"><input type="range" min="0" max="80" step="5" :value="Number(settings.wallpaper_scrim||70)" :disabled="busy" aria-label="壁纸遮罩" @change="saveSetting('wallpaper_scrim',($event.target as HTMLInputElement).value)"></div></label>
  </section>

  <section v-if="props.section==='settings'" class="admin-section lucky-section">
    <h3 class="section-title">Lucky 反向代理同步</h3>
    <p class="hint">从 Lucky 的「Web 服务」规则自动生成导航卡片：外网域名作为访问地址、后端地址作为内网地址。规则消失后卡片标记为失效但不会删除；删除的卡片不会被再次创建。</p>
    <p v-if="luckyError" class="alert alert-error">{{luckyError}}</p>
    <p v-if="luckyResult" class="alert alert-info">本次同步：新建 {{luckyResult.created}} 张，更新 {{luckyResult.updated}} 张，标记失效 {{luckyResult.marked_missing}} 张，跳过 {{luckyResult.skipped}} 张<span v-if="luckyResult.errors.length">；错误 {{luckyResult.errors.length}} 条：{{luckyResult.errors.slice(0,3).join('；')}}</span></p>
    <label class="setting-row"><span>启用同步<small>关闭后不会访问 Lucky，已生成的卡片保留</small></span><div class="setting-control"><input type="checkbox" :checked="luckyDraft.enabled" :disabled="luckyBusy" @change="luckyDraft.enabled=($event.target as HTMLInputElement).checked"></div></label>
    <label class="setting-row"><span>自动同步<small>后台定时拉取 Lucky 规则</small></span><div class="setting-control"><input type="checkbox" :checked="luckyDraft.auto_sync" :disabled="luckyBusy" @change="luckyDraft.auto_sync=($event.target as HTMLInputElement).checked"></div></label>
    <label class="setting-row"><span>同步间隔（分钟）<small>最小 15，最大 1440</small></span><div class="setting-control"><input type="number" min="15" max="1440" :value="luckyDraft.auto_sync_interval_minutes" :disabled="luckyBusy" aria-label="同步间隔" @change="luckyDraft.auto_sync_interval_minutes=Number(($event.target as HTMLInputElement).value)"></div></label>
    <label class="setting-row"><span>Lucky 后台地址<small>例如 http://192.168.1.10:16601</small></span><div class="setting-control"><input :value="luckyDraft.base_url" :disabled="luckyBusy" placeholder="http://192.168.1.10:16601" aria-label="Lucky 后台地址" @change="luckyDraft.base_url=($event.target as HTMLInputElement).value.trim()"></div></label>
    <label class="setting-row"><span>OpenToken<small>Lucky 后台「安全」里的 OpenToken</small></span><div class="setting-control"><input type="password" :value="luckyDraft.open_token" :disabled="luckyBusy" aria-label="OpenToken" @change="luckyDraft.open_token=($event.target as HTMLInputElement).value.trim()"></div></label>
    <label class="setting-row"><span>默认分组<small>新卡片放入的分组，留空自动选择「常用网站」</small></span><div class="setting-control"><select :value="luckyDraft.default_group_id" :disabled="luckyBusy" aria-label="默认分组" @change="luckyDraft.default_group_id=Number(($event.target as HTMLInputElement).value)"><option :value="0">自动选择</option><option v-for="g in luckyGroups" :key="g.id" :value="g.id">{{g.title}}</option></select></div></label>
    <div class="form-row admin-actions">
      <button type="button" class="btn btn-primary btn-sm" :disabled="luckyBusy" @click="saveLucky">保存配置</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="luckyBusy||!lucky?.enabled" @click="syncLucky(false)"><AppIcon name="refresh" :size="13"/>立即同步</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="luckyBusy||!lucky?.enabled" @click="syncLucky(true)">恢复已跳过规则并同步</button>
    </div>
    <p class="hint">上次同步：{{formatTime(lucky?.last_sync_at??null)}}<span v-if="lucky?.deleted_rule_ids.length"> · 已跳过 {{lucky.deleted_rule_ids.length}} 条已删除规则</span></p>
    <template v-if="luckyMissing.length">
      <h3 class="section-title">失效卡片（Lucky 中已不存在）</h3>
      <ul class="list">
        <li v-for="card in luckyMissing" :key="card.id" class="list-row">
          <span class="meta"><strong>{{card.title}}</strong><small>{{card.rule_id}}</small></span>
          <span class="list-actions"><button type="button" class="btn btn-danger btn-sm" :disabled="luckyBusy" @click="removeMissing(card)">删除卡片</button></span>
        </li>
      </ul>
    </template>
  </section>

  <section v-if="props.section==='users'" class="admin-section">
    <h3 class="section-title">创建用户</h3>
    <form class="admin-form" @submit.prevent="addUser">
      <input v-model="email" type="email" required placeholder="邮箱" aria-label="邮箱">
      <input v-model="displayName" required placeholder="显示名称" aria-label="显示名称">
      <input v-model="password" type="password" minlength="12" required placeholder="初始密码（至少 12 位）" aria-label="初始密码">
      <select v-model="roleCode" aria-label="角色"><option v-for="r in roles" :key="r.id" :value="r.code">{{r.name}} · {{r.code}}</option></select>
      <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">创建用户</button>
    </form>
    <h3 class="section-title">用户列表</h3>
    <ul class="list">
      <li v-for="u in users" :key="u.id" class="list-row">
        <span class="meta"><strong>{{u.display_name}}</strong><small>{{u.email}} · {{u.status}}</small></span>
        <span class="list-actions">
          <select :value="u.roles[0]||'user'" aria-label="角色" @change="assignRole(u,($event.target as HTMLSelectElement).value)"><option v-for="r in roles" :key="r.id" :value="r.code">{{r.code}}</option></select>
          <button type="button" class="btn btn-secondary btn-sm" @click="setStatus(u)">{{u.status==='active'?'停用':'启用'}}</button>
          <button type="button" class="btn btn-secondary btn-sm" @click="viewSessions(u)">会话</button>
          <button type="button" class="btn btn-secondary btn-sm" @click="resetPassword(u)">重置密码</button>
        </span>
      </li>
    </ul>
    <div v-if="sessionUser" class="session-panel">
      <h3 class="section-title">{{sessionUser.display_name}} 的登录会话</h3>
      <ul class="list">
        <li v-for="s in sessions" :key="s.id" class="list-row">
          <span class="meta"><strong>会话 #{{s.id}}</strong><small>创建 {{new Date(s.created_at).toLocaleString()}} · 到期 {{new Date(s.expires_at).toLocaleString()}}</small></span>
          <span class="list-actions"><button v-if="!s.revoked_at" type="button" class="btn btn-secondary btn-sm" @click="revokeSession(s.id)">撤销</button><small v-else class="hint">已撤销</small></span>
        </li>
      </ul>
    </div>
    <h3 class="section-title">新建角色</h3>
    <form class="admin-form" @submit.prevent="addRole">
      <input v-model="roleCodeNew" required placeholder="角色代码（如 editor）" aria-label="角色代码">
      <input v-model="roleName" required placeholder="角色名称" aria-label="角色名称">
      <input v-model="rolePermissions" placeholder="权限代码，逗号分隔" aria-label="权限代码">
      <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">创建角色</button>
    </form>
    <p class="hint">权限代码：dashboard.read、dashboard.write、system.read、system.admin。内置 admin 角色受保护。</p>
    <ul class="list">
      <li v-for="r in roles" :key="r.id" class="list-row">
        <span class="meta"><strong>{{r.name}} · {{r.code}}</strong><small>{{r.permissions.join(', ')||'无权限'}}</small></span>
        <span v-if="!['admin','user'].includes(r.code)" class="list-actions"><button type="button" class="btn btn-secondary btn-sm" @click="editRolePermissions(r)">编辑权限</button><button type="button" class="btn btn-danger btn-sm" @click="deleteRole(r)">删除角色</button></span>
      </li>
    </ul>
  </section>

  <section v-if="props.section==='import'" class="admin-section">
    <h3 class="section-title">导入浏览器书签</h3>
    <p class="hint">支持 Chrome / Edge / Firefox 导出的 HTML 书签文件（Netscape 格式）。文件夹会转为分组，书签会转为快捷卡片，重复链接自动跳过。</p>
    <form class="admin-form" @submit.prevent>
      <input type="file" accept=".html,.htm,text/html" :disabled="importBusy" aria-label="书签 HTML 文件" @change="importBookmarks">
      <span class="hint">{{importBusy?'正在导入…':'选择书签 HTML 文件后自动开始导入'}}</span>
    </form>
    <h3 class="section-title">导入 V1 数据</h3>
    <p class="hint">粘贴 Sun-Panel V1 的 JSON 数据（支持 <code>{"items":[...]}</code>、<code>{"data":[...]}</code> 或裸数组；每项可用 name/title、url/href、desc/description、icon/logo 字段）。</p>
    <form class="admin-form" @submit.prevent="importV1">
      <textarea v-model="importJSON" rows="6" class="import-textarea" placeholder='{"items":[{"name":"GitHub","url":"https://github.com"}]}'></textarea>
      <button type="submit" class="btn btn-primary btn-sm" :disabled="importBusy||!importJSON.trim()">{{importBusy?'导入中…':'导入 V1 数据'}}</button>
    </form>
    <p v-if="importResult" class="alert alert-info">最近一次导入：{{describeImport(importResult)}}</p>
  </section>
</div>
</template>
