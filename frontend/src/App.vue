
<script setup lang="ts">
import {computed,onMounted,onUnmounted,ref} from 'vue'
import {api,notesApi,systemApi,microAppsApi,trustedSourcesApi,type TrustedSource,type Dashboard,type Group,type Card,type CardInput,type AppEntry,type QuickNote,type MicroApp} from './api'
import AdminPanel from './AdminPanel.vue'
import PasswordPanel from './PasswordPanel.vue'
const dashboard=ref<Dashboard|null>(null),user=ref<{email:string;display_name:string;roles:string[];permissions:string[]}|null>(null)
const publicMode=ref(false),publicData=ref<Awaited<ReturnType<typeof api.publicDashboard>>|null>(null)
const loading=ref(true),busy=ref(false),error=ref('')
const showApps=ref(false),showAdmin=ref(false),apps=ref<AppEntry[]>([]),microApps=ref<MicroApp[]>([]),trustedSources=ref<TrustedSource[]>([]),appsLoading=ref(false)
const now=ref(new Date()),notes=ref<QuickNote[]>([]),noteTitle=ref(''),noteContent=ref(''),notesBusy=ref(false),searchText=ref('')
const systemStatus=ref<Awaited<ReturnType<typeof systemApi.status>>|null>(null),systemStatusError=ref('')
let clockTimer:number|undefined
const email=ref(''),password=ref(''),bootstrapToken=ref(''),bootstrapName=ref(''),loginMode=ref(false),bootstrapMode=ref(false),showPassword=ref(false),showGroup=ref(false),showCard=ref(false)
const groupTitle=ref(''),cardTitle=ref(''),cardURL=ref(''),cardDescription=ref(''),cardIcon=ref('↗')
const cardSize=ref<CardInput['size']>('1x1'),cardPublic=ref(false),target=ref<number|null>(null),editingCard=ref<number|null>(null)
const draggedCard=ref<number|null>(null),draggedGroup=ref<number|null>(null)
const greeting=computed(()=>{const h=new Date().getHours();return h<11?'早上好':h<14?'中午好':h<18?'下午好':'晚上好'})
async function load(){loading.value=true;error.value='';try{if(window.location.pathname.replace(/\/$/,'')==='/public'){publicMode.value=true;publicData.value=await api.publicDashboard();return}publicMode.value=false;user.value=await api.me();dashboard.value=await api.dashboard()}catch(e){error.value=e instanceof Error?e.message:'加载失败'}finally{loading.value=false}}
async function loadApps(){appsLoading.value=true;try{apps.value=await api.apps();microApps.value=await microAppsApi.list();trustedSources.value=await trustedSourcesApi.list();if(apps.value.some(x=>x.app.key==='quick-notes'&&x.installed&&x.enabled))await loadNotes();if(apps.value.some(x=>x.app.key==='system-status'&&x.installed&&x.enabled))await loadSystemStatus()}catch(e){error.value=e instanceof Error?e.message:'应用列表加载失败'}finally{appsLoading.value=false}}
async function loadNotes(){try{notes.value=await notesApi.list()}catch(e){error.value=e instanceof Error?e.message:'便签加载失败'}}
async function addNote(){if(!noteTitle.value.trim()||!noteContent.value.trim())return;notesBusy.value=true;try{await notesApi.create(noteTitle.value,noteContent.value);noteTitle.value='';noteContent.value='';await loadNotes()}catch(e){error.value=e instanceof Error?e.message:'便签保存失败'}finally{notesBusy.value=false}}
async function deleteNote(id:number){try{await notesApi.remove(id);await loadNotes()}catch(e){error.value=e instanceof Error?e.message:'便签删除失败'}}
async function loadSystemStatus(){systemStatusError.value='';try{systemStatus.value=await systemApi.status()}catch(e){systemStatusError.value=e instanceof Error?e.message:'当前账户无权查看系统状态'}}
function runSearch(){const q=searchText.value.trim();if(q)window.open('https://www.google.com/search?q='+encodeURIComponent(q),'_blank','noopener,noreferrer')}
async function toggleApps(){showApps.value=!showApps.value;if(showApps.value)await loadApps()}
async function installApp(key:string){busy.value=true;try{await api.installApp(key);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function uninstallApp(key:string){if(!confirm('确定卸载此应用？'))return;busy.value=true;try{await api.uninstallApp(key);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function toggleApp(item:import('./api').AppEntry){busy.value=true;try{await api.updateApp(item.app.key,!item.enabled);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function installMicroApp(item:MicroApp){try{await microAppsApi.install(item.id);await loadApps()}catch(e){error.value=String(e)}}
async function uninstallMicroApp(item:MicroApp){try{await microAppsApi.uninstall(item.id);await loadApps()}catch(e){error.value=String(e)}}
async function toggleMicroApp(item:MicroApp){try{await microAppsApi.toggle(item.id,!item.installation_enabled);await loadApps()}catch(e){error.value=String(e)}}

async function login(){busy.value=true;try{await api.login(email.value,password.value);loginMode.value=false;bootstrapMode.value=false;await load()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function bootstrap(){busy.value=true;try{await api.bootstrap(bootstrapToken.value,email.value,bootstrapName.value,password.value);await api.login(email.value,password.value);loginMode.value=false;bootstrapMode.value=false;bootstrapToken.value='';await load()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function logout(){await api.logout();user.value=null;dashboard.value=null}
async function addGroup(){if(!groupTitle.value.trim())return;await api.createGroup(groupTitle.value.trim());showGroup.value=false;groupTitle.value='';dashboard.value=await api.dashboard()}
function resetCard(){editingCard.value=null;cardTitle.value='';cardURL.value='';cardDescription.value='';cardIcon.value='↗';cardSize.value='1x1';cardPublic.value=false}
function openAddCard(groupId:number){target.value=groupId;resetCard();showCard.value=true}
function openEditCard(groupId:number,c:Card){target.value=groupId;editingCard.value=c.id;cardTitle.value=c.title;cardURL.value=c.url;cardDescription.value=c.description;cardIcon.value=c.icon||'↗';cardSize.value=c.size as CardInput['size'];cardPublic.value=c.is_public;showCard.value=true}
async function saveCard(){if(!target.value||!cardTitle.value.trim())return;busy.value=true;try{const input:CardInput={title:cardTitle.value.trim(),url:cardURL.value.trim(),description:cardDescription.value.trim(),icon:cardIcon.value.trim(),kind:'link',size:cardSize.value,is_public:cardPublic.value};await api.saveCard(target.value,input,editingCard.value||undefined);showCard.value=false;resetCard();dashboard.value=await api.dashboard()}catch(e){error.value=String(e)}finally{busy.value=false}}
function openCard(c:Card){if(c.url)window.open(c.url,'_blank','noopener,noreferrer')}
async function delCard(c:Card){if(confirm('删除快捷卡片“'+c.title+'”？')){await api.deleteCard(c.id);dashboard.value=await api.dashboard()}}
async function delGroup(g:Group){if(confirm('删除分组“'+g.title+'”及其卡片？')){await api.deleteGroup(g.id);dashboard.value=await api.dashboard()}}
async function renameGroup(g:Group){const value=prompt('修改分组名称',g.title);if(value?.trim()){await api.updateGroup(g.id,value.trim());dashboard.value=await api.dashboard()}}
async function onCardDrop(group:Group,targetCard:Card){if(draggedCard.value===null||draggedCard.value===targetCard.id)return;const cards=[...group.cards];const from=cards.findIndex(x=>x.id===draggedCard.value),to=cards.findIndex(x=>x.id===targetCard.id);if(from<0||to<0)return;const [moved]=cards.splice(from,1);cards.splice(to,0,moved);group.cards=cards;draggedCard.value=null;try{await api.reorderCards(group.id,cards.map(x=>x.id))}catch(e){error.value=String(e);dashboard.value=await api.dashboard()}}
async function onGroupDrop(targetGroup:Group){if(draggedGroup.value===null||draggedGroup.value===targetGroup.id||!dashboard.value)return;const groups=[...dashboard.value.groups];const from=groups.findIndex(x=>x.id===draggedGroup.value),to=groups.findIndex(x=>x.id===targetGroup.id);if(from<0||to<0)return;const [moved]=groups.splice(from,1);groups.splice(to,0,moved);dashboard.value.groups=groups;draggedGroup.value=null;try{await api.reorderGroups(groups.map(x=>x.id))}catch(e){error.value=String(e);dashboard.value=await api.dashboard()}}
onMounted(()=>{load();clockTimer=window.setInterval(()=>{now.value=new Date()},1000)})
onUnmounted(()=>{if(clockTimer!==undefined)window.clearInterval(clockTimer)})
</script>
<template>
<div class="app-shell">
<header class="topbar"><a class="brand"><span class="brand-icon">S</span><span>Sun-Panel <b>Next</b></span></a><div v-if="user" class="user-area"><button @click="toggleApps">应用中心</button><button v-if="user.permissions?.includes('system.admin')" @click="showAdmin=true">系统管理</button><span>{{user.display_name||user.email}}</span><button @click="showPassword=true">修改密码</button><button @click="logout">退出</button></div></header>
<main class="content">
<section v-if="!publicMode" class="welcome"><div><p class="overline">YOUR PERSONAL SPACE</p><h1>{{greeting}}<span v-if="user">，{{user.display_name||'欢迎回来'}}</span></h1><p class="subheading">把常用服务与工具，收纳在一个清爽的工作台。</p></div><div class="welcome-mark">✦</div></section>
<section v-if="showApps && user" class="apps-panel">
<div class="apps-heading"><div><p class="overline">APP CENTER</p><h2>应用中心</h2><p class="subheading">安装、启用或停用工作台内置工具。</p></div><button class="panel-close" @click="showApps=false">收起 ×</button></div>
<div v-if="appsLoading" class="empty-state">正在加载应用…</div>
<div v-else class="apps-grid">
<article v-for="item in apps" :key="item.app.key" class="app-tile">
<div class="app-tile-top"><span class="app-icon">{{item.app.icon==='clock'?'◷':item.app.icon==='activity'?'⌁':item.app.icon==='search'?'⌕':'✎'}}</span><span class="app-category">{{item.app.category}}</span></div>
<h3>{{item.app.name}}</h3><p>{{item.app.description}}</p>
<div class="app-tile-actions"><button v-if="!item.installed" :disabled="busy" @click="installApp(item.app.key)">安装</button><template v-else><button :disabled="busy" @click="toggleApp(item)">{{item.enabled?'停用':'启用'}}</button><button class="subtle-action" :disabled="busy" @click="uninstallApp(item.app.key)">卸载</button></template></div>
</article>
</div>
<div v-if="trustedSources.length" class="trusted-sources"><p class="overline">TRUSTED SOURCES</p><a v-for="source in trustedSources" :key="source.id" :href="source.url" target="_blank" rel="noopener noreferrer">{{source.name}} ↗</a><p class="widget-muted">从可信发布页下载 ZIP 后，由管理员上传到本平台。</p></div>
<div v-if="microApps.length" class="micro-app-grid"><article v-for="item in microApps" :key="item.id" class="app-tile"><div class="app-tile-top"><span class="app-icon">◇</span><span class="app-category">微应用 · {{item.version}}</span></div><h3>{{item.name}}</h3><p>{{item.description}}</p><div class="app-tile-actions"><button v-if="!item.installed" @click="installMicroApp(item)">安装</button><template v-else><button @click="toggleMicroApp(item)">{{item.installation_enabled?'停用':'启用'}}</button><button class="subtle-action" @click="uninstallMicroApp(item)">卸载</button></template></div></article></div>
<div v-if="apps.some(x=>x.app.key==='clock'&&x.installed&&x.enabled)" class="widget-grid">
<article class="widget-card clock-widget"><p class="overline">LOCAL TIME</p><div class="clock-time">{{now.toLocaleTimeString('zh-CN',{hour12:false})}}</div><p>{{now.toLocaleDateString('zh-CN',{year:'numeric',month:'long',day:'numeric',weekday:'long'})}}</p></article>
</div>
<div v-if="apps.some(x=>x.app.key==='search'&&x.installed&&x.enabled)" class="widget-card search-widget"><p class="overline">WEB SEARCH</p><form class="search-form" @submit.prevent="runSearch"><input v-model="searchText" placeholder="输入关键词，使用 Google 搜索"><button class="primary-button">搜索</button></form></div>
<div v-if="apps.some(x=>x.app.key==='system-status'&&x.installed&&x.enabled)" class="widget-card system-widget"><div class="widget-title"><div><p class="overline">RUNTIME STATUS</p><h3>服务运行状态</h3></div><button class="panel-close" @click="loadSystemStatus">刷新</button></div><p v-if="systemStatusError" class="widget-muted">{{systemStatusError}}</p><div v-else-if="systemStatus" class="status-grid"><div><small>服务状态</small><b>{{systemStatus.status}}</b></div><div><small>运行时间</small><b>{{systemStatus.uptime}}</b></div><div><small>Go 版本</small><b>{{systemStatus.go_version}}</b></div><div><small>Goroutines</small><b>{{systemStatus.goroutines}}</b></div><div><small>进程内存</small><b>{{(systemStatus.memory_alloc_bytes/1024/1024).toFixed(1)}} MB</b></div><div><small>系统分配</small><b>{{(systemStatus.memory_sys_bytes/1024/1024).toFixed(1)}} MB</b></div></div><div v-if="systemStatus && systemStatus.host_metrics" class="status-grid host-status"><div><small>CPU 核数 / 负载</small><b>{{systemStatus.host_metrics.cpu_count}} 核 · {{systemStatus.host_metrics.load_average?.map(x=>x.toFixed(2)).join(' / ')||'—'}}</b></div><div><small>运行环境内存可用</small><b>{{(systemStatus.host_metrics.memory_available_bytes/1024/1024/1024).toFixed(1)}} / {{(systemStatus.host_metrics.memory_total_bytes/1024/1024/1024).toFixed(1)}} GB</b></div><div><small>容器根文件系统可用</small><b>{{(systemStatus.host_metrics.disk_available_bytes/1024/1024/1024).toFixed(1)}} / {{(systemStatus.host_metrics.disk_total_bytes/1024/1024/1024).toFixed(1)}} GB</b></div><div><small>内核运行时间</small><b>{{Math.floor(systemStatus.host_metrics.uptime_seconds/3600)}} 小时</b></div><div><small>网络接收累计（容器网络）</small><b>{{(systemStatus.host_metrics.network_rx_bytes/1024/1024).toFixed(1)}} MB</b></div><div><small>网络发送累计（容器网络）</small><b>{{(systemStatus.host_metrics.network_tx_bytes/1024/1024).toFixed(1)}} MB</b></div></div><p class="widget-muted">运行环境指标读取 Linux /proc 与容器根文件系统统计；容器网络为累计流量，非实时速率。进程内存为 Go 服务自身指标。</p></div>
<div v-if="apps.some(x=>x.app.key==='quick-notes'&&x.installed&&x.enabled)" class="widget-card notes-widget"><div class="widget-title"><div><p class="overline">QUICK NOTES</p><h3>我的便签</h3></div><span class="widget-muted">{{notes.length}} 条</span></div><form class="note-form" @submit.prevent="addNote"><input v-model="noteTitle" maxlength="120" required placeholder="便签标题"><textarea v-model="noteContent" maxlength="4000" required placeholder="记录需要记住的内容…"></textarea><button class="primary-button" :disabled="notesBusy">{{notesBusy?'保存中…':'保存便签'}}</button></form><div v-if="notes.length" class="notes-list"><article v-for="note in notes" :key="note.id" class="note-item"><div><strong>{{note.title}}</strong><p>{{note.content}}</p><small>{{new Date(note.updated_at).toLocaleString('zh-CN')}}</small></div><button @click="deleteNote(note.id)" title="删除便签">×</button></article></div><p v-else class="widget-muted">还没有便签，添加一条试试。</p></div>
<div v-for="item in microApps.filter(x=>x.installed&&x.installation_enabled)" :key="'frame-'+item.id" class="widget-card micro-app-frame"><div class="widget-title"><h3>{{item.name}}</h3><span class="widget-muted">隔离运行</span></div><iframe :src="'/api/v1/micro-apps/'+item.id+'/content/'" sandbox="allow-scripts" loading="lazy" referrerpolicy="no-referrer" :title="item.name"></iframe></div>
<p class="apps-footnote">时钟显示当前浏览器本地时间；搜索默认使用 Google；便签保存在当前账户下。系统状态显示后端进程与当前容器可见的运行环境指标，不等同于宿主机完整监控。</p>
</section>
<div v-if="error" class="notice">{{error}} <button @click="loginMode=true">登录</button><button @click="load">重试</button></div>
<div v-if="loading" class="empty-state">正在加载工作台…</div>
<section v-if="!loading && publicMode && publicData" class="public-page"><div class="public-heading"><p class="overline">PUBLIC WORKSPACE</p><h1>公开导航</h1><p class="subheading">由管理员允许公开展示的快捷入口。</p></div><section v-for="group in publicData.groups" :key="group.title" class="group-section"><div class="section-heading"><h2>{{group.title}}</h2></div><div class="card-grid"><a v-for="card in group.cards" :key="card.url+card.title" class="link-card public-link-card" :class="'size-'+card.size" :href="card.url" target="_blank" rel="noopener noreferrer"><div class="card-top"><span class="app-icon">{{card.icon||'↗'}}</span></div><div><strong>{{card.title}}</strong><p>{{card.description||card.url}}</p></div></a></div></section><p v-if="!publicData.groups.length" class="empty-state">当前没有公开的导航卡片。</p></section>
<template v-else-if="!publicMode && dashboard">
<section v-for="g in dashboard.groups" :key="g.id" class="group-section" draggable="true" @dragstart="draggedGroup=g.id" @dragover.prevent @drop.stop="onGroupDrop(g)" @dragend="draggedGroup=null">
<div class="section-heading"><div><h2>{{g.title}}</h2><span class="count">{{g.cards?.length||0}} 个快捷入口</span></div><div class="group-tools"><button @click="openAddCard(g.id)">＋ 添加卡片</button><button title="重命名" @click="renameGroup(g)">✎</button><button title="删除分组" @click="delGroup(g)">×</button></div></div>
<div class="card-grid">
<article v-for="c in g.cards" :key="c.id" class="link-card" :class="'size-'+c.size" tabindex="0" draggable="true" @dragstart.stop="draggedCard=c.id" @dragover.prevent @drop.stop="onCardDrop(g,c)" @dragend="draggedCard=null" @click="c.url&&openCard(c)">
<div class="card-top"><span class="app-icon">{{c.icon||'↗'}}</span><div class="card-actions"><button title="编辑" @click.stop="openEditCard(g.id,c)">✎</button><button title="删除" @click.stop="delCard(c)">×</button></div></div>
<div><strong>{{c.title}}</strong><p>{{c.description||c.url||'点击打开'}}</p></div></article>
<button v-if="!g.cards?.length" class="add-tile" @click="openAddCard(g.id)">＋ 添加第一个快捷入口</button>
</div></section>
<button class="add-group" @click="showGroup=true">＋ 新建分组</button>
</template>
<div v-else-if="!publicMode" class="empty-state"><h2>登录以使用你的工作台</h2><p>首次部署请使用 Bootstrap Token 创建第一个管理员账户。</p><button class="primary-button" @click="loginMode=true;bootstrapMode=true">首次初始化管理员</button><button class="secondary-button" @click="loginMode=true;bootstrapMode=false">已有账户，立即登录</button></div>
<footer class="footer">SUN-PANEL NEXT · PERSONAL WORKSPACE</footer>
<AdminPanel v-if="showAdmin" @close="showAdmin=false" />
<PasswordPanel v-if="showPassword" @close="showPassword=false" />
</main>
<div v-if="showGroup||showCard||loginMode" class="modal-backdrop" @click.self="showGroup=false;showCard=false;loginMode=false">
<form class="dialog" @submit.prevent="loginMode?(bootstrapMode?bootstrap():login()):showGroup?addGroup():saveCard()">
<button type="button" class="dialog-close" @click="showGroup=false;showCard=false;loginMode=false">×</button>
<p class="overline">{{loginMode?'ACCOUNT':showGroup?'ORGANIZE':'QUICK LINK'}}</p><h2>{{loginMode?(bootstrapMode?'初始化管理员':'登录工作台'):showGroup?'新建分组':editingCard?'编辑快捷卡片':'添加快捷卡片'}}</h2>
<template v-if="loginMode"><label>邮箱<input v-model="email" type="email" required></label><label v-if="bootstrapMode">显示名称<input v-model="bootstrapName" maxlength="100" required></label><label v-if="bootstrapMode">Bootstrap Token<input v-model="bootstrapToken" type="password" required autocomplete="off"></label><label>密码<input v-model="password" type="password" :minlength="bootstrapMode?12:1" required></label><p v-if="bootstrapMode" class="widget-muted">密码至少 12 位。Bootstrap Token 来自服务器环境变量，初始化成功后将自动关闭。</p></template>
<template v-else-if="showGroup"><label>分组名称<input v-model="groupTitle" required maxlength="100" placeholder="例如：开发工具"></label></template>
<template v-else><label>卡片名称<input v-model="cardTitle" required maxlength="120" placeholder="例如：GitHub"></label><label>网址<input v-model="cardURL" type="url" placeholder="https://github.com"></label><label>说明<input v-model="cardDescription" maxlength="500" placeholder="可选说明"></label><label>图标<input v-model="cardIcon" maxlength="32" placeholder="↗"></label><label class="public-card-toggle"><input v-model="cardPublic" type="checkbox"> 允许在公开工作台展示此卡片</label><label>卡片尺寸<select v-model="cardSize"><option value="1x1">1 × 1</option><option value="2x1">2 × 1</option><option value="1x2">1 × 2</option><option value="2x2">2 × 2</option><option value="2x4">2 × 4</option><option value="full">全宽</option></select></label></template>
<button class="primary-button" :disabled="busy">{{busy?'处理中…':loginMode?(bootstrapMode?'创建管理员并登录':'登录'):showGroup?'创建分组':editingCard?'保存修改':'添加卡片'}}</button>
</form></div></div>
</template>
