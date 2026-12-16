<script setup lang="ts">
import {onMounted,ref,watch} from 'vue'
import {api,adminApi,importApi,luckyApi,wallpapersApi,describeError,isAuthError,type AdminUser,type AdminRole,type ImportResult,type SettingValue,type WallpaperItem,type LuckyConfig,type LuckySyncResult,type LuckyMissingCard} from './api'
import {useI18n,type MessageKey} from './i18n'
import AppIcon from './components/AppIcon.vue'
/** 系统管理的管理员分区：外层面板负责导航与外壳，这里只负责内容与数据。 */
const props=defineProps<{section:'settings'|'users'|'import'}>()
const emit=defineEmits<{appearanceChanged:[]}>()
const {t,lang}=useI18n()
const WALLPAPER_GRADIENTS:Record<string,string>={
  aurora:'radial-gradient(ellipse at 20% 0%, rgba(64,196,190,.55), transparent 60%), radial-gradient(ellipse at 80% 10%, rgba(138,92,255,.5), transparent 60%)',
  sunset:'radial-gradient(ellipse at 15% 5%, rgba(255,122,89,.55), transparent 60%), radial-gradient(ellipse at 85% 0%, rgba(255,196,90,.5), transparent 60%)',
  ocean:'radial-gradient(ellipse at 20% 10%, rgba(47,107,255,.55), transparent 60%), radial-gradient(ellipse at 85% 20%, rgba(0,194,203,.45), transparent 55%)',
  forest:'radial-gradient(ellipse at 18% 0%, rgba(70,180,120,.55), transparent 60%), radial-gradient(ellipse at 82% 15%, rgba(180,200,90,.4), transparent 55%)'
}
const GRADIENT_KEYS=['aurora','sunset','ocean','forest'] as const
const gradientLabel:Record<string,MessageKey>={aurora:'admin.gradientAurora',sunset:'admin.gradientSunset',ocean:'admin.gradientOcean',forest:'admin.gradientForest'}
const switchItems=[{key:'public_access_enabled',label:'admin.publicAccess',hint:'admin.publicAccessHint'},{key:'micro_app_upload_enabled',label:'admin.microUpload',hint:'admin.microUploadHint'}] as const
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
const wallpaperType=()=>String(settings.value.wallpaper_type||'none')
function applyLucky(c:LuckyConfig){lucky.value=c;luckyDraft.value={enabled:c.enabled,auto_sync:c.auto_sync,auto_sync_interval_minutes:c.auto_sync_interval_minutes,base_url:c.base_url,open_token:c.open_token,default_group_id:c.default_group_id}}
function roleLabel(role:{code:string;name:string}):string{if(role.code==='admin')return t('admin.roleAdmin');if(role.code==='user')return t('admin.roleUser');return role.name}
let refreshSeq=0
function fail(e:unknown){error.value=isAuthError(e)?t('admin.sessionExpired'):describeError(e)}
/** 统一写操作包装：串行化重复点击、清空旧提示、统一错误映射。 */
async function run(task:()=>Promise<void>):Promise<void>{if(busy.value)return;busy.value=true;error.value='';notice.value='';try{await task()}catch(e){fail(e)}finally{busy.value=false}}
/** 每个分区只拉取自己需要的数据，避免一次请求全部管理员接口。 */
async function refresh(){const seq=++refreshSeq;loading.value=true;error.value='';try{if(props.section==='settings'){const [nextSettings,nextWallpapers,nextLucky,nextMissing,nextDashboard]=await Promise.all([adminApi.settings(),wallpapersApi.list(),luckyApi.config(),luckyApi.missingCards(),api.dashboard()]);if(seq!==refreshSeq)return;settings.value=nextSettings;wallpapers.value=nextWallpapers.items;applyLucky(nextLucky);luckyMissing.value=nextMissing;luckyGroups.value=nextDashboard.groups.map(g=>({id:g.id,title:g.title}));wallpaperURLDraft.value=String(nextSettings.wallpaper_url||'');siteTitleDraft.value=String(nextSettings.site_title||'Sun-Panel');siteLogoDraft.value=String(nextSettings.site_logo_url||'')}else if(props.section==='users'){const [nextUsers,nextRoles]=await Promise.all([adminApi.users(),adminApi.roles()]);if(seq!==refreshSeq)return;users.value=nextUsers;roles.value=nextRoles}}catch(e){if(seq===refreshSeq)fail(e)}finally{if(seq===refreshSeq)loading.value=false}}
async function saveSetting(key:string,value:SettingValue){if(busy.value)return;busy.value=true;error.value='';notice.value='';try{await adminApi.updateSetting(key,value);settings.value[key]=value;notice.value=t('admin.saved');if(key.startsWith('wallpaper_')||key==='site_title'||key==='site_logo_url'||key==='show_site_logo'||key==='show_site_title')emit('appearanceChanged')}catch(e){fail(e);settings.value={...settings.value}}finally{busy.value=false}}
/** 切换到渐变模式时若当前地址不是内置预设，自动启用第一个预设，避免出现“选了渐变却什么都不变”。 */
async function changeWallpaperType(type:string){
  await saveSetting('wallpaper_type',type)
  if(type==='gradient'){
    const current=String(settings.value.wallpaper_url||'')
    if(!(current in WALLPAPER_GRADIENTS))await saveSetting('wallpaper_url','aurora')
  }
}
async function useGradient(key:string){await saveSetting('wallpaper_type','gradient');await saveSetting('wallpaper_url',key);wallpaperURLDraft.value=key}
/** 壁纸文件上传后直接写入设置并启用图片模式，避免再手动填地址。 */
async function uploadWallpaper(event:Event){
  const input=event.target as HTMLInputElement,file=input.files?.[0];if(!file||wallpaperBusy.value)return
  wallpaperBusy.value=true;wallpaperError.value=''
  try{const item=await wallpapersApi.upload(file);wallpapers.value=[item,...wallpapers.value];await saveSetting('wallpaper_type','image');await saveSetting('wallpaper_url',item.url);wallpaperURLDraft.value=item.url;notice.value=t('admin.wallpaperUploaded')}catch(e){wallpaperError.value=describeError(e)}finally{wallpaperBusy.value=false;input.value=''}
}
async function removeWallpaper(item:WallpaperItem){
  if(wallpaperBusy.value)return
  wallpaperBusy.value=true;wallpaperError.value=''
  try{await wallpapersApi.remove(item.name);wallpapers.value=wallpapers.value.filter(x=>x.name!==item.name);if(String(settings.value.wallpaper_url||'')===item.url)await saveSetting('wallpaper_url','');notice.value=t('admin.wallpaperDeleted')}catch(e){wallpaperError.value=describeError(e)}finally{wallpaperBusy.value=false}
}
async function useWallpaper(item:WallpaperItem){
  await saveSetting('wallpaper_type','image');await saveSetting('wallpaper_url',item.url);wallpaperURLDraft.value=item.url
}
function luckyFail(e:unknown){luckyError.value=describeError(e)}
async function saveLucky(){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';luckyResult.value=null;try{const saved=await luckyApi.updateConfig({...luckyDraft.value});applyLucky(saved);notice.value=t('admin.luckyConfigSaved')}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
async function syncLucky(restore=false){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';luckyResult.value=null;try{luckyResult.value=await luckyApi.sync(restore);applyLucky(await luckyApi.config());luckyMissing.value=await luckyApi.missingCards();emit('appearanceChanged');notice.value=t('admin.luckySynced')}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
async function removeMissing(card:LuckyMissingCard){if(luckyBusy.value)return;luckyBusy.value=true;luckyError.value='';try{await luckyApi.deleteMissing([card.id]);luckyMissing.value=luckyMissing.value.filter(x=>x.id!==card.id);emit('appearanceChanged');notice.value=t('admin.luckyDeleted')}catch(e){luckyFail(e)}finally{luckyBusy.value=false}}
function formatTime(raw:string|null){if(!raw)return t('admin.never');const d=new Date(raw);return isNaN(d.getTime())?raw:d.toLocaleString(lang.value==='zh'?'zh-CN':'en-US')}
async function addUser(){return run(async()=>{await adminApi.createUser({email:email.value,display_name:displayName.value,password:password.value,role_code:roleCode.value});email.value='';displayName.value='';password.value='';await refresh();notice.value=t('admin.userCreated')})}
function setStatus(u:AdminUser){return run(async()=>{await adminApi.setUserStatus(u.id,u.status==='active'?'disabled':'active');await refresh()})}
function assignRole(u:AdminUser,code:string){return run(async()=>{await adminApi.assignRole(u.id,code);await refresh()})}
function resetPassword(u:AdminUser){
  const next=prompt(t('admin.passwordPrompt',{name:u.display_name}))
  if(next===null)return
  const value=next.trim()
  if(value.length<12){error.value=t('admin.passwordTooShort');return}
  if(!confirm(t('admin.passwordConfirm',{name:u.display_name})))return
  return run(async()=>{await adminApi.resetUserPassword(u.id,value);notice.value=t('admin.passwordReset');await refresh()})
}
async function addRole(){return run(async()=>{await adminApi.createRole({code:roleCodeNew.value,name:roleName.value,description:t('admin.roleDescription'),permissions:rolePermissions.value.split(',').map(x=>x.trim()).filter(Boolean)});roleCodeNew.value='';roleName.value='';await refresh()})}
async function viewSessions(u:AdminUser){sessionUser.value=u;sessions.value=[];await run(async()=>{sessions.value=await adminApi.userSessions(u.id)})}
function revokeSession(id:number){return run(async()=>{await adminApi.revokeSession(id);if(sessionUser.value)sessions.value=await adminApi.userSessions(sessionUser.value.id)})}
async function editRolePermissions(r:AdminRole){const raw=prompt(t('admin.permissionsPrompt'),r.permissions.join(','));if(raw===null)return;return run(async()=>{await adminApi.setRolePermissions(r.id,raw.split(',').map(x=>x.trim()).filter(Boolean));await refresh()})}
function deleteRole(r:AdminRole){if(!confirm(t('admin.deleteRoleConfirm',{code:r.code})))return;return run(async()=>{await adminApi.deleteRole(r.id);await refresh()})}
const importBusy=ref(false),importResult=ref<ImportResult|null>(null),importJSON=ref('')
function describeImport(r:ImportResult){let out=t('admin.importCreated',{groups:r.groups_created,cards:r.cards_created});if(r.skipped)out+=t('admin.importSkipped',{count:r.skipped});if(r.truncated)out+=t('admin.importTruncated');return out}
async function importBookmarks(event:Event){const input=event.target as HTMLInputElement;const file=input.files?.[0];if(!file||importBusy.value)return;importBusy.value=true;error.value='';notice.value='';importResult.value=null;try{importResult.value=await importApi.bookmarks(file);notice.value=t('admin.bookmarkDone',{summary:describeImport(importResult.value)})}catch(e){fail(e)}finally{importBusy.value=false;input.value=''}}
async function importV1(){const text=importJSON.value.trim();if(!text||importBusy.value)return;importBusy.value=true;error.value='';notice.value='';importResult.value=null;try{let payload:unknown;try{payload=JSON.parse(text)}catch{throw new Error(t('admin.invalidJson'))}importResult.value=await importApi.v1(payload);notice.value=t('admin.v1Done',{summary:describeImport(importResult.value)})}catch(e){fail(e)}finally{importBusy.value=false}}
onMounted(()=>{void refresh()})
/** 切换分区时按需重新加载该分区数据。 */
watch(()=>props.section,()=>{error.value='';notice.value='';void refresh()})
</script>
<template>
<div class="admin-sections">
  <p v-if="error" class="alert alert-error">{{error}}</p>
  <p v-if="notice" class="alert alert-info">{{notice}}</p>
  <p v-if="loading" class="hint">{{t('admin.loading')}}</p>

  <section v-if="props.section==='settings'" class="admin-section">
    <h3 class="section-title">{{t('admin.sysSwitch')}}</h3>
    <div v-for="item in switchItems" :key="item.key" class="setting-row">
      <span>{{t(item.label)}}<small>{{t(item.hint)}}</small></span>
      <div class="setting-control">
        <label class="switch">
          <input type="checkbox" :checked="!!settings[item.key]" :disabled="busy" :aria-label="t(item.label)" @change="saveSetting(item.key,($event.target as HTMLInputElement).checked)">
          <span class="switch-track"></span>
        </label>
      </div>
    </div>

    <h3 class="section-title">{{t('admin.appearance')}}</h3>
    <div class="setting-row">
      <span>{{t('admin.siteTitle')}}<small>{{t('admin.siteTitleHint')}}</small></span>
      <div class="setting-control">
        <input v-model="siteTitleDraft" :disabled="busy" maxlength="40" placeholder="Sun-Panel" :aria-label="t('admin.siteTitle')">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||(siteTitleDraft.trim()||'Sun-Panel')===String(settings.site_title||'Sun-Panel')" @click="saveSetting('site_title',siteTitleDraft.trim())">{{t('admin.saveTitle')}}</button>
      </div>
    </div>
    <div class="setting-row">
      <span>{{t('admin.siteLogo')}}<small>{{t('admin.siteLogoHint')}}</small></span>
      <div class="setting-control">
        <input v-model="siteLogoDraft" :disabled="busy" maxlength="2048" placeholder="https://example.com/logo.png" :aria-label="t('admin.siteLogo')">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||siteLogoDraft.trim()===String(settings.site_logo_url||'')" @click="saveSetting('site_logo_url',siteLogoDraft.trim())">{{t('admin.saveLogo')}}</button>
      </div>
    </div>
    <div class="setting-row">
      <span>{{t('admin.showLogo')}}<small>{{t('admin.showLogoHint')}}</small></span>
      <div class="setting-control">
        <label class="switch">
          <input type="checkbox" :checked="settings.show_site_logo!=='false'" :disabled="busy" :aria-label="t('admin.showLogo')" @change="saveSetting('show_site_logo',($event.target as HTMLInputElement).checked)">
          <span class="switch-track"></span>
        </label>
      </div>
    </div>
    <div class="setting-row">
      <span>{{t('admin.showSiteTitle')}}<small>{{t('admin.showSiteTitleHint')}}</small></span>
      <div class="setting-control">
        <label class="switch">
          <input type="checkbox" :checked="settings.show_site_title!=='false'" :disabled="busy" :aria-label="t('admin.showSiteTitle')" @change="saveSetting('show_site_title',($event.target as HTMLInputElement).checked)">
          <span class="switch-track"></span>
        </label>
      </div>
    </div>
    <div class="setting-row">
      <span>{{t('admin.wallpaperType')}}<small>{{t('admin.wallpaperTypeHint')}}</small></span>
      <div class="setting-control">
        <select :value="wallpaperType()" :disabled="busy" :aria-label="t('admin.wallpaperType')" @change="changeWallpaperType(($event.target as HTMLSelectElement).value)">
          <option value="none">{{t('admin.wallpaperNone')}}</option>
          <option value="gradient">{{t('admin.wallpaperGradient')}}</option>
          <option value="image">{{t('admin.wallpaperImage')}}</option>
        </select>
      </div>
    </div>
    <div v-if="wallpaperType()==='gradient'" class="setting-row setting-row-stack">
      <span>{{t('admin.wallpaperPreset')}}<small>{{t('admin.wallpaperPresetHint')}}</small></span>
      <div class="setting-control">
        <div class="gradient-picker" role="group" :aria-label="t('admin.wallpaperPreset')">
          <button v-for="key in GRADIENT_KEYS" :key="key" type="button" class="gradient-option" :class="{active:settings.wallpaper_url===key}" :disabled="busy" :aria-pressed="settings.wallpaper_url===key" @click="useGradient(key)">
            <span class="gradient-preview" :style="{backgroundImage:WALLPAPER_GRADIENTS[key]}"></span>
            <span>{{t(gradientLabel[key])}}</span>
          </button>
        </div>
      </div>
    </div>
    <template v-if="wallpaperType()==='image'">
      <div class="setting-row">
        <span>{{t('admin.wallpaperUrl')}}<small>{{t('admin.wallpaperUrlHint')}}</small></span>
        <div class="setting-control">
          <input v-model="wallpaperURLDraft" :disabled="busy" :placeholder="t('admin.wallpaperUrlPlaceholder')" :aria-label="t('admin.wallpaperUrl')">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="busy||wallpaperURLDraft===String(settings.wallpaper_url||'')" @click="saveSetting('wallpaper_url',wallpaperURLDraft.trim())">{{t('admin.saveUrl')}}</button>
        </div>
      </div>
      <div class="setting-row">
        <span>{{t('admin.uploadWallpaper')}}<small>{{t('admin.uploadWallpaperHint')}}</small></span>
        <div class="setting-control"><input type="file" accept="image/png,image/jpeg,image/webp" :disabled="wallpaperBusy" :aria-label="t('admin.uploadWallpaper')" @change="uploadWallpaper"><span class="hint">{{wallpaperBusy?t('admin.processing'):t('admin.selectFileHint')}}</span></div>
      </div>
      <p v-if="wallpaperError" class="alert alert-error">{{wallpaperError}}</p>
      <ul v-if="wallpapers.length" class="list">
        <li v-for="item in wallpapers" :key="item.name" class="list-row">
          <span class="meta"><strong>{{item.name.slice(0,12)}}…</strong><small>{{(item.size/1024).toFixed(0)}} KB</small></span>
          <span class="list-actions"><button type="button" class="btn btn-secondary btn-sm" :disabled="busy||wallpaperBusy" @click="useWallpaper(item)">{{t('admin.setAsWallpaper')}}</button><button type="button" class="btn btn-danger btn-sm" :disabled="wallpaperBusy" @click="removeWallpaper(item)">{{t('admin.delete')}}</button></span>
        </li>
      </ul>
    </template>
    <div class="setting-row">
      <span>{{t('admin.wallpaperScrim')}}<small>{{t('admin.wallpaperScrimHint')}}</small></span>
      <div class="setting-control"><input type="range" min="0" max="80" step="5" :value="Number(settings.wallpaper_scrim||70)" :disabled="busy" :aria-label="t('admin.wallpaperScrim')" @change="saveSetting('wallpaper_scrim',($event.target as HTMLInputElement).value)"></div>
    </div>
  </section>

  <section v-if="props.section==='settings'" class="admin-section lucky-section">
    <h3 class="section-title">{{t('admin.luckyTitle')}}</h3>
    <p class="hint">{{t('admin.luckyHint')}}</p>
    <p v-if="luckyError" class="alert alert-error">{{luckyError}}</p>
    <p v-if="luckyResult" class="alert alert-info">{{t('admin.luckyResult',{created:luckyResult.created,updated:luckyResult.updated,missing:luckyResult.marked_missing,skipped:luckyResult.skipped})}}<span v-if="luckyResult.errors.length">{{t('admin.luckyErrors',{count:luckyResult.errors.length,list:luckyResult.errors.slice(0,3).join('；')})}}</span></p>
    <div class="setting-row">
      <span>{{t('admin.luckyEnable')}}<small>{{t('admin.luckyEnableHint')}}</small></span>
      <div class="setting-control">
        <label class="switch">
          <input type="checkbox" :checked="luckyDraft.enabled" :disabled="luckyBusy" :aria-label="t('admin.luckyEnable')" @change="luckyDraft.enabled=($event.target as HTMLInputElement).checked">
          <span class="switch-track"></span>
        </label>
      </div>
    </div>
    <div class="setting-row">
      <span>{{t('admin.luckyAuto')}}<small>{{t('admin.luckyAutoHint')}}</small></span>
      <div class="setting-control">
        <label class="switch">
          <input type="checkbox" :checked="luckyDraft.auto_sync" :disabled="luckyBusy" :aria-label="t('admin.luckyAuto')" @change="luckyDraft.auto_sync=($event.target as HTMLInputElement).checked">
          <span class="switch-track"></span>
        </label>
      </div>
    </div>
    <label class="setting-row"><span>{{t('admin.luckyInterval')}}<small>{{t('admin.luckyIntervalHint')}}</small></span><div class="setting-control"><input type="number" min="15" max="1440" :value="luckyDraft.auto_sync_interval_minutes" :disabled="luckyBusy" :aria-label="t('admin.luckyInterval')" @change="luckyDraft.auto_sync_interval_minutes=Number(($event.target as HTMLInputElement).value)"></div></label>
    <label class="setting-row"><span>{{t('admin.luckyBaseUrl')}}<small>{{t('admin.luckyBaseUrlHint')}}</small></span><div class="setting-control"><input :value="luckyDraft.base_url" :disabled="luckyBusy" placeholder="http://192.168.1.10:16601" :aria-label="t('admin.luckyBaseUrl')" @change="luckyDraft.base_url=($event.target as HTMLInputElement).value.trim()"></div></label>
    <label class="setting-row"><span>{{t('admin.luckyToken')}}<small>{{t('admin.luckyTokenHint')}}</small></span><div class="setting-control"><input type="password" :value="luckyDraft.open_token" :disabled="luckyBusy" :aria-label="t('admin.luckyToken')" @change="luckyDraft.open_token=($event.target as HTMLInputElement).value.trim()"></div></label>
    <label class="setting-row"><span>{{t('admin.luckyDefaultGroup')}}<small>{{t('admin.luckyDefaultGroupHint')}}</small></span><div class="setting-control"><select :value="luckyDraft.default_group_id" :disabled="luckyBusy" :aria-label="t('admin.luckyDefaultGroup')" @change="luckyDraft.default_group_id=Number(($event.target as HTMLInputElement).value)"><option :value="0">{{t('admin.luckyAutoGroup')}}</option><option v-for="g in luckyGroups" :key="g.id" :value="g.id">{{g.title}}</option></select></div></label>
    <div class="form-row admin-actions">
      <button type="button" class="btn btn-primary btn-sm" :disabled="luckyBusy" @click="saveLucky">{{t('admin.luckySave')}}</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="luckyBusy||!lucky?.enabled" @click="syncLucky(false)"><AppIcon name="refresh" :size="13"/>{{t('admin.luckySync')}}</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="luckyBusy||!lucky?.enabled" @click="syncLucky(true)">{{t('admin.luckyRestore')}}</button>
    </div>
    <p class="hint">{{t('admin.luckyLastSync',{time:formatTime(lucky?.last_sync_at??null)})}}<span v-if="lucky?.deleted_rule_ids.length">{{t('admin.luckySkipped',{count:lucky.deleted_rule_ids.length})}}</span></p>
    <template v-if="luckyMissing.length">
      <h3 class="section-title">{{t('admin.luckyMissing')}}</h3>
      <ul class="list">
        <li v-for="card in luckyMissing" :key="card.id" class="list-row">
          <span class="meta"><strong>{{card.title}}</strong><small>{{card.rule_id}}</small></span>
          <span class="list-actions"><button type="button" class="btn btn-danger btn-sm" :disabled="luckyBusy" @click="removeMissing(card)">{{t('admin.luckyDeleteCard')}}</button></span>
        </li>
      </ul>
    </template>
  </section>

  <section v-if="props.section==='users'" class="admin-section">
    <h3 class="section-title">{{t('admin.createUser')}}</h3>
    <form class="admin-form" @submit.prevent="addUser">
      <input v-model="email" type="email" required :placeholder="t('admin.email')" :aria-label="t('admin.email')">
      <input v-model="displayName" required :placeholder="t('admin.displayName')" :aria-label="t('admin.displayName')">
      <input v-model="password" type="password" minlength="12" required :placeholder="t('admin.initialPassword')" :aria-label="t('admin.initialPassword')">
      <select v-model="roleCode" :aria-label="t('admin.role')"><option v-for="r in roles" :key="r.id" :value="r.code">{{roleLabel(r)}}</option></select>
      <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">{{t('admin.createUserBtn')}}</button>
    </form>
    <h3 class="section-title">{{t('admin.userList')}}</h3>
    <ul class="list">
      <li v-for="u in users" :key="u.id" class="list-row">
        <span class="meta"><strong>{{u.display_name}}</strong><small>{{u.email}} · {{u.status==='active'?t('admin.statusActive'):t('admin.statusDisabled')}}</small></span>
        <span class="list-actions">
          <select :value="u.roles[0]||'user'" :aria-label="t('admin.role')" @change="assignRole(u,($event.target as HTMLSelectElement).value)"><option v-for="r in roles" :key="r.id" :value="r.code">{{roleLabel(r)}}</option></select>
          <button type="button" class="btn btn-secondary btn-sm" @click="setStatus(u)">{{u.status==='active'?t('admin.disable'):t('admin.enable')}}</button>
          <button type="button" class="btn btn-secondary btn-sm" @click="viewSessions(u)">{{t('admin.sessions')}}</button>
          <button type="button" class="btn btn-secondary btn-sm" @click="resetPassword(u)">{{t('admin.resetPassword')}}</button>
        </span>
      </li>
    </ul>
    <div v-if="sessionUser" class="session-panel">
      <h3 class="section-title">{{t('admin.sessionsTitle',{name:sessionUser.display_name})}}</h3>
      <ul class="list">
        <li v-for="s in sessions" :key="s.id" class="list-row">
          <span class="meta"><strong>{{t('admin.session',{id:s.id})}}</strong><small>{{t('admin.created',{time:new Date(s.created_at).toLocaleString(lang==='zh'?'zh-CN':'en-US')})}} · {{t('admin.expires',{time:new Date(s.expires_at).toLocaleString(lang==='zh'?'zh-CN':'en-US')})}}</small></span>
          <span class="list-actions"><button v-if="!s.revoked_at" type="button" class="btn btn-secondary btn-sm" @click="revokeSession(s.id)">{{t('admin.revoke')}}</button><small v-else class="hint">{{t('admin.revoked')}}</small></span>
        </li>
      </ul>
    </div>
    <h3 class="section-title">{{t('admin.createRole')}}</h3>
    <form class="admin-form" @submit.prevent="addRole">
      <input v-model="roleCodeNew" required :placeholder="t('admin.roleCode')" :aria-label="t('admin.roleCode')">
      <input v-model="roleName" required :placeholder="t('admin.roleName')" :aria-label="t('admin.roleName')">
      <input v-model="rolePermissions" :placeholder="t('admin.permissions')" :aria-label="t('admin.permissions')">
      <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">{{t('admin.createRoleBtn')}}</button>
    </form>
    <p class="hint">{{t('admin.permissionsHint')}}</p>
    <ul class="list">
      <li v-for="r in roles" :key="r.id" class="list-row">
        <span class="meta"><strong>{{roleLabel(r)}}</strong><small>{{r.permissions.join(', ')||t('admin.noPermissions')}}</small></span>
        <span v-if="!['admin','user'].includes(r.code)" class="list-actions"><button type="button" class="btn btn-secondary btn-sm" @click="editRolePermissions(r)">{{t('admin.editPermissions')}}</button><button type="button" class="btn btn-danger btn-sm" @click="deleteRole(r)">{{t('admin.deleteRole')}}</button></span>
      </li>
    </ul>
  </section>

  <section v-if="props.section==='import'" class="admin-section">
    <h3 class="section-title">{{t('admin.importBookmarks')}}</h3>
    <p class="hint">{{t('admin.importBookmarksHint')}}</p>
    <form class="admin-form" @submit.prevent>
      <input type="file" accept=".html,.htm,text/html" :disabled="importBusy" :aria-label="t('admin.importBookmarks')" @change="importBookmarks">
      <span class="hint">{{importBusy?t('admin.importing'):t('admin.importFileHint')}}</span>
    </form>
    <h3 class="section-title">{{t('admin.importV1')}}</h3>
    <p class="hint">{{t('admin.importV1Hint')}}</p>
    <form class="admin-form" @submit.prevent="importV1">
      <textarea v-model="importJSON" rows="6" class="import-textarea" placeholder='{"items":[{"name":"GitHub","url":"https://github.com"}]}'></textarea>
      <button type="submit" class="btn btn-primary btn-sm" :disabled="importBusy||!importJSON.trim()">{{importBusy?t('admin.importingBtn'):t('admin.importV1Btn')}}</button>
    </form>
    <p v-if="importResult" class="alert alert-info">{{t('admin.importResult',{summary:describeImport(importResult)})}}</p>
  </section>
</div>
</template>
