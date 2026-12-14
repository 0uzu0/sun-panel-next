<script setup lang="ts">
import {ref} from 'vue'
import {api} from './api'
const emit=defineEmits<{close:[]}>()
const current=ref(''),next=ref(''),confirm=ref(''),busy=ref(false),error=ref(''),success=ref('')
async function submit(){error.value='';success.value='';if(next.value.length<12){error.value='新密码至少 12 位';return}if(next.value!==confirm.value){error.value='两次输入的新密码不一致';return}busy.value=true;try{await api.changePassword(current.value,next.value);current.value='';next.value='';confirm.value='';success.value='密码已修改，其他登录会话已撤销'}catch(e){error.value=e instanceof Error?e.message:'修改失败'}finally{busy.value=false}}
</script>
<template><div class="modal-backdrop" @click.self="emit('close')"><form class="dialog" @submit.prevent="submit"><button type="button" class="dialog-close" @click="emit('close')">×</button><p class="overline">ACCOUNT SECURITY</p><h2>修改密码</h2><label>当前密码<input v-model="current" type="password" required autocomplete="current-password"></label><label>新密码<input v-model="next" type="password" minlength="12" maxlength="128" required autocomplete="new-password"></label><label>确认新密码<input v-model="confirm" type="password" minlength="12" maxlength="128" required autocomplete="new-password"></label><p v-if="error" class="admin-error">{{error}}</p><p v-if="success" class="admin-notice">{{success}}</p><button class="primary-button" :disabled="busy">{{busy?'保存中…':'更新密码'}}</button></form></div></template>
