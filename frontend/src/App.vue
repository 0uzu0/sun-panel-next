
<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {api,type Dashboard,type Group,type Card,type CardInput} from './api'
const dashboard=ref<Dashboard|null>(null),user=ref<{email:string;display_name:string}|null>(null)
const loading=ref(true),busy=ref(false),error=ref('')
const showApps=ref(false),apps=ref<import('./api').AppEntry[]>([]),appsLoading=ref(false)
const email=ref(''),password=ref(''),loginMode=ref(false),showGroup=ref(false),showCard=ref(false)
const groupTitle=ref(''),cardTitle=ref(''),cardURL=ref(''),cardDescription=ref(''),cardIcon=ref('↗')
const cardSize=ref<CardInput['size']>('1x1'),target=ref<number|null>(null),editingCard=ref<number|null>(null)
const draggedCard=ref<number|null>(null),draggedGroup=ref<number|null>(null)
const greeting=computed(()=>{const h=new Date().getHours();return h<11?'早上好':h<14?'中午好':h<18?'下午好':'晚上好'})
async function load(){loading.value=true;error.value='';try{user.value=await api.me();dashboard.value=await api.dashboard()}catch(e){error.value=e instanceof Error?e.message:'加载失败'}finally{loading.value=false}}
async function loadApps(){appsLoading.value=true;try{apps.value=await api.apps()}catch(e){error.value=e instanceof Error?e.message:'应用列表加载失败'}finally{appsLoading.value=false}}
async function toggleApps(){showApps.value=!showApps.value;if(showApps.value)await loadApps()}
async function installApp(key:string){busy.value=true;try{await api.installApp(key);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function uninstallApp(key:string){if(!confirm('确定卸载此应用？'))return;busy.value=true;try{await api.uninstallApp(key);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function toggleApp(item:import('./api').AppEntry){busy.value=true;try{await api.updateApp(item.app.key,!item.enabled);await loadApps()}catch(e){error.value=String(e)}finally{busy.value=false}}

async function login(){busy.value=true;try{await api.login(email.value,password.value);loginMode.value=false;await load()}catch(e){error.value=String(e)}finally{busy.value=false}}
async function logout(){await api.logout();user.value=null;dashboard.value=null}
async function addGroup(){if(!groupTitle.value.trim())return;await api.createGroup(groupTitle.value.trim());showGroup.value=false;groupTitle.value='';dashboard.value=await api.dashboard()}
function resetCard(){editingCard.value=null;cardTitle.value='';cardURL.value='';cardDescription.value='';cardIcon.value='↗';cardSize.value='1x1'}
function openAddCard(groupId:number){target.value=groupId;resetCard();showCard.value=true}
function openEditCard(groupId:number,c:Card){target.value=groupId;editingCard.value=c.id;cardTitle.value=c.title;cardURL.value=c.url;cardDescription.value=c.description;cardIcon.value=c.icon||'↗';cardSize.value=c.size as CardInput['size'];showCard.value=true}
async function saveCard(){if(!target.value||!cardTitle.value.trim())return;busy.value=true;try{const input:CardInput={title:cardTitle.value.trim(),url:cardURL.value.trim(),description:cardDescription.value.trim(),icon:cardIcon.value.trim(),kind:'link',size:cardSize.value};await api.saveCard(target.value,input,editingCard.value||undefined);showCard.value=false;resetCard();dashboard.value=await api.dashboard()}catch(e){error.value=String(e)}finally{busy.value=false}}
function openCard(c:Card){if(c.url)window.open(c.url,'_blank','noopener,noreferrer')}
async function delCard(c:Card){if(confirm('删除快捷卡片“'+c.title+'”？')){await api.deleteCard(c.id);dashboard.value=await api.dashboard()}}
async function delGroup(g:Group){if(confirm('删除分组“'+g.title+'”及其卡片？')){await api.deleteGroup(g.id);dashboard.value=await api.dashboard()}}
async function renameGroup(g:Group){const value=prompt('修改分组名称',g.title);if(value?.trim()){await api.updateGroup(g.id,value.trim());dashboard.value=await api.dashboard()}}
async function onCardDrop(group:Group,targetCard:Card){if(draggedCard.value===null||draggedCard.value===targetCard.id)return;const cards=[...group.cards];const from=cards.findIndex(x=>x.id===draggedCard.value),to=cards.findIndex(x=>x.id===targetCard.id);if(from<0||to<0)return;const [moved]=cards.splice(from,1);cards.splice(to,0,moved);group.cards=cards;draggedCard.value=null;try{await api.reorderCards(group.id,cards.map(x=>x.id))}catch(e){error.value=String(e);dashboard.value=await api.dashboard()}}
async function onGroupDrop(targetGroup:Group){if(draggedGroup.value===null||draggedGroup.value===targetGroup.id||!dashboard.value)return;const groups=[...dashboard.value.groups];const from=groups.findIndex(x=>x.id===draggedGroup.value),to=groups.findIndex(x=>x.id===targetGroup.id);if(from<0||to<0)return;const [moved]=groups.splice(from,1);groups.splice(to,0,moved);dashboard.value.groups=groups;draggedGroup.value=null;try{await api.reorderGroups(groups.map(x=>x.id))}catch(e){error.value=String(e);dashboard.value=await api.dashboard()}}
onMounted(load)
</script>
<template>
<div class="app-shell">
<header class="topbar"><a class="brand"><span class="brand-icon">S</span><span>Sun-Panel <b>Next</b></span></a><div v-if="user" class="user-area"><button @click="toggleApps">应用中心</button><span>{{user.display_name||user.email}}</span><button @click="logout">退出</button></div></header>
<main class="content">
<section class="welcome"><div><p class="overline">YOUR PERSONAL SPACE</p><h1>{{greeting}}<span v-if="user">，{{user.display_name||'欢迎回来'}}</span></h1><p class="subheading">把常用服务与工具，收纳在一个清爽的工作台。</p></div><div class="welcome-mark">✦</div></section>
<section v-if="showApps && user" class="apps-panel">
<div class="apps-heading"><div><p class="overline">APP CENTER</p><h2>应用中心</h2><p class="subheading">安装、启用或停用工作台内置工具。</p></div><button class="panel-close" @click="showApps=false">收起 ×</button></div>
<div v-if="appsLoading" class="empty-state">正在加载应用…</div>
<div v-else class="apps-grid">
<article v-for="item in apps" :key="item.app.key" class="app-tile">
<div class="app-tile-top"><span class="app-icon">{{item.app.icon==='clock'?'◷':item.app.icon==='activity'?'⌁':item.app.icon==='search'?'⌕':'✎'}}</span><span class="app-category">{{item.app.category}}</span></div>
<h3>{{item.app.name}}</h3><p>{{item.app.description}}</p>
<div class="app-tile-actions"><button v-if="!item.installed" :disabled="busy" @click="installApp(item.app.key)">安装</button><template v-else><button :disabled="busy" @click="toggleApp(item)">{{item.enabled?'停用':'启用'}}</button><button class="subtle-action" :disabled="busy" @click="uninstallApp(item.app.key)">卸载</button></template></div>
</article>
</div><p class="apps-footnote">内置应用安装状态按当前用户隔离。系统状态、便签和搜索的完整交互将在后续 M3 工作中继续完善。</p>
</section>
<div v-if="error" class="notice">{{error}} <button @click="loginMode=true">登录</button><button @click="load">重试</button></div>
<div v-if="loading" class="empty-state">正在加载工作台…</div>
<template v-else-if="dashboard">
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
<div v-else class="empty-state"><h2>登录以使用你的工作台</h2><p>首次使用请先通过管理员初始化接口创建账户。</p><button class="primary-button" @click="loginMode=true">管理员登录</button></div>
<footer class="footer">SUN-PANEL NEXT · M2 DASHBOARD</footer>
</main>
<div v-if="showGroup||showCard||loginMode" class="modal-backdrop" @click.self="showGroup=false;showCard=false;loginMode=false">
<form class="dialog" @submit.prevent="loginMode?login():showGroup?addGroup():saveCard()">
<button type="button" class="dialog-close" @click="showGroup=false;showCard=false;loginMode=false">×</button>
<p class="overline">{{loginMode?'ACCOUNT':showGroup?'ORGANIZE':'QUICK LINK'}}</p><h2>{{loginMode?'登录工作台':showGroup?'新建分组':editingCard?'编辑快捷卡片':'添加快捷卡片'}}</h2>
<template v-if="loginMode"><label>邮箱<input v-model="email" type="email" required></label><label>密码<input v-model="password" type="password" required></label></template>
<template v-else-if="showGroup"><label>分组名称<input v-model="groupTitle" required maxlength="100" placeholder="例如：开发工具"></label></template>
<template v-else><label>卡片名称<input v-model="cardTitle" required maxlength="120" placeholder="例如：GitHub"></label><label>网址<input v-model="cardURL" type="url" placeholder="https://github.com"></label><label>说明<input v-model="cardDescription" maxlength="500" placeholder="可选说明"></label><label>图标<input v-model="cardIcon" maxlength="32" placeholder="↗"></label><label>卡片尺寸<select v-model="cardSize"><option value="1x1">1 × 1</option><option value="2x1">2 × 1</option><option value="1x2">1 × 2</option><option value="2x2">2 × 2</option><option value="2x4">2 × 4</option><option value="full">全宽</option></select></label></template>
<button class="primary-button" :disabled="busy">{{busy?'处理中…':loginMode?'登录':showGroup?'创建分组':editingCard?'保存修改':'添加卡片'}}</button>
</form></div></div>
</template>
