<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { BookOpen, Library, Search, Upload, Globe2, ShieldCheck, LogOut, KeyRound, ArrowRight, AlertCircle, LoaderCircle, Eye, EyeOff, Flame } from 'lucide-vue-next'
import { api, ApiError, message } from './api'
import type { User } from './types'
import { usernamePattern, usernameError, passwordError } from './validation'
import LibraryView from './components/LibraryView.vue'
import RankingView from './components/RankingView.vue'
import SearchView from './components/SearchView.vue'
import BookView from './components/BookView.vue'
import ReaderView from './components/ReaderView.vue'
import AdminView from './components/AdminView.vue'
import ConfirmModal from './components/ConfirmModal.vue'
const user=ref<User|null>(null), starting=ref(true), setup=ref(false), startupError=ref(''), error=ref(''), notice=ref(''), busy=ref(false)
const appVersion=ref('0.0.34'), adminUnlocked=ref(sessionStorage.getItem('reader_admin_unlocked')==='true')
let versionClicks: number[] = []
function onVersionClick(e?: KeyboardEvent | MouseEvent){if(e && 'repeat' in e && (e as KeyboardEvent).repeat)return;const now=Date.now();versionClicks=versionClicks.filter(t=>now-t<3000);versionClicks.push(now);if(versionClicks.length>=5){versionClicks=[];if(user.value?.role==='admin'){adminUnlocked.value=true;sessionStorage.setItem('reader_admin_unlocked','true');notice.value='已解锁管理控制台权限'}else if(user.value){error.value='当前账号非管理员，无权开启管理控制台'}}}
const username=ref(''), password=ref(''), setupToken=ref(''), showPassword=ref(false), showToken=ref(false), currentPassword=ref(''), newPassword=ref(''), confirmPassword=ref('')
const route=ref(location.hash.slice(1)||'/library'), reader=ref<InstanceType<typeof ReaderView>|null>(null)
const parts=computed(()=>route.value.split('?')[0].split('/').filter(Boolean)), isReader=computed(()=>parts.value[0]==='read'), changingPassword=computed(()=>user.value?.mustChangePassword || parts.value[0]==='password')
let routing=false
async function syncRoute(){ if(routing)return; const next=location.hash.slice(1)||'/library'; if(next===route.value)return; if(reader.value && !await reader.value.canLeave()){ routing=true; location.hash=route.value; setTimeout(()=>routing=false,0); return } document.querySelectorAll('details.mobile-account-menu[open]').forEach(el=>el.removeAttribute('open')); route.value=next; error.value=''; notice.value=''; window.scrollTo(0,0) }
function expired(){user.value=null;adminUnlocked.value=false;sessionStorage.removeItem('reader_admin_unlocked');error.value='登录已过期，请重新登录。'}
async function initialize(){starting.value=true;startupError.value='';try{const [setupRes,sys]=await Promise.all([api<{required:boolean}>('/setup'),api<{version?:string}>('/system/info').catch(()=>null)]);setup.value=setupRes.required;if(sys?.version)appVersion.value=sys.version;if(!setup.value){try{user.value=await api<User>('/auth/me')}catch(e){if(!(e instanceof ApiError&&e.status===401))throw e}}}catch(e){startupError.value=message(e)}finally{starting.value=false}}
async function authenticate(){
  error.value=usernameError(username.value)||(setup.value?passwordError(password.value):'')
  if(error.value)return
  busy.value=true;notice.value=''
  try{
    if(setup.value){
      await api('/setup','POST',{username:username.value,password:password.value,setupToken:setupToken.value})
      setup.value=false;setupToken.value='';password.value='';notice.value='管理员已创建，请使用刚设置的密码登录。'
    }else{
      await api('/auth/login','POST',{username:username.value,password:password.value})
      try{user.value=await api<User>('/auth/me')}catch(e){
        if(e instanceof ApiError&&e.status===401)throw new Error('登录成功但浏览器未能保持会话。请确认允许本站 Cookie，并请管理员检查 HTTPS 与安全 Cookie 配置。')
        throw e
      }
      password.value='';location.hash='/library'
    }
  }catch(e){error.value=message(e)}finally{busy.value=false}
}
async function logout(){if(reader.value&&!await reader.value.canLeave())return;busy.value=true;error.value='';try{await api('/auth/logout','POST');user.value=null;adminUnlocked.value=false;sessionStorage.removeItem('reader_admin_unlocked');window.dispatchEvent(new Event('user-logged-out'));route.value='/library';location.hash='/library'}catch(e){error.value=message(e)}finally{busy.value=false}}
async function changePassword(){error.value=passwordError(newPassword.value);notice.value='';if(error.value)return;if(newPassword.value!==confirmPassword.value){error.value='两次输入的新密码不一致。';return}busy.value=true;try{await api('/auth/password','PUT',{currentPassword:currentPassword.value,newPassword:newPassword.value});user.value=await api<User>('/auth/me');currentPassword.value='';newPassword.value='';confirmPassword.value='';notice.value='密码已更新。';location.hash='/library'}catch(e){error.value=message(e)}finally{busy.value=false}}
onMounted(()=>{initialize();window.addEventListener('hashchange',syncRoute);window.addEventListener('session-expired',expired)})
onUnmounted(()=>{window.removeEventListener('hashchange',syncRoute);window.removeEventListener('session-expired',expired)})
function skipToMain(){const main=document.getElementById('main-content');main?.focus();main?.scrollIntoView({block:'start'})}
</script>
<template>
  <a class="skip-link" href="#main-content" @click.prevent="skipToMain">跳至主要内容</a>
  <div v-if="starting" class="startup" role="status"><BookOpen :size="40"/><h1>阅间</h1><p><LoaderCircle class="spin"/> 正在加载…</p></div>
  <div v-else-if="startupError" class="startup"><AlertCircle :size="40"/><h1>无法连接服务</h1><p class="error" role="alert">{{startupError}}</p><button class="primary" @click="initialize">重新连接</button></div>
  <main v-else-if="!user" id="main-content" tabindex="-1" class="auth-layout">
    <section class="auth-story"><div class="brand-badge-container"><a class="brand" href="#/library"><span class="brand-symbol"><BookOpen/></span><span>阅间 <small>READER GO</small></span></a><span class="app-version-tag" role="button" tabindex="0" :title="'v' + appVersion" @click.stop.prevent="onVersionClick" @keydown.enter.stop.prevent="onVersionClick" @keydown.space.stop.prevent="onVersionClick">v{{appVersion}}</span></div><div class="auth-quote"><h1>阅间</h1><p>轻量自托管在线阅读空间。专注排版细节、极速流式搜书与离线畅读。</p><div class="auth-highlights"><span>多主题沉浸排版</span><span>多源流式检索</span><span>离线缓存同步</span></div></div></section>
    <section class="auth-form-wrap"><form class="auth-form" @submit.prevent="authenticate"><div class="auth-form-head"><h2>{{setup?'初始化管理员':'欢迎回来'}}</h2><p class="muted">{{setup?'首次启动需创建管理员账号以开启阅读服务':'登录你的个人书架与阅读进度'}}</p></div><div v-if="error" class="error" role="alert">{{error}}</div><div v-if="notice" class="success" role="status">{{notice}}</div><label>用户名<input v-model.trim="username" autocomplete="username" required minlength="3" maxlength="32" :pattern="usernamePattern" title="3–32 位字母、数字、下划线或连字符" placeholder="输入用户名"/></label><label>密码<span class="input-with-toggle"><input v-model="password" :type="showPassword?'text':'password'" :autocomplete="setup?'new-password':'current-password'" required maxlength="72" placeholder="输入密码"/><button type="button" class="input-toggle-btn" :aria-label="showPassword?'隐藏密码':'显示密码'" @click="showPassword=!showPassword"><EyeOff v-if="showPassword" :size="16"/><Eye v-else :size="16"/></button></span></label><label v-if="setup">初始化令牌<span class="input-with-toggle"><input v-model="setupToken" :type="showToken?'text':'password'" autocomplete="off" required placeholder="输入服务端 READER_SETUP_TOKEN"/><button type="button" class="input-toggle-btn" :aria-label="showToken?'隐藏令牌':'显示令牌'" @click="showToken=!showToken"><EyeOff v-if="showToken" :size="16"/><Eye v-else :size="16"/></button></span></label><button class="primary wide" :disabled="busy"><LoaderCircle v-if="busy" class="spin"/>{{busy?'请稍候…':setup?'创建管理员':'登录'}}<ArrowRight v-if="!busy" :size="18"/></button></form></section>
  </main>
  <div v-else :class="['app-layout',{'reading-layout':isReader&&!changingPassword}]">
    <aside v-if="!isReader||changingPassword" class="sidebar"><div class="brand-badge-container"><a class="brand" href="#/library"><span class="brand-symbol"><BookOpen/></span><span>阅间<small>READER GO</small></span></a><span class="app-version-tag" role="button" tabindex="0" :title="'v' + appVersion" @click.stop.prevent="onVersionClick" @keydown.enter.stop.prevent="onVersionClick" @keydown.space.stop.prevent="onVersionClick">v{{appVersion}}</span></div><p class="nav-caption">阅读</p><nav aria-label="主要导航"><a href="#/library" :class="{active:parts[0]==='library'}" :aria-current="parts[0]==='library'?'page':undefined"><Library/><span>书架</span></a><a href="#/ranking" :class="{active:parts[0]==='ranking'}" :aria-current="parts[0]==='ranking'?'page':undefined"><Flame/><span>排行榜</span></a><a href="#/search" :class="{active:parts[0]==='search'}" :aria-current="parts[0]==='search'?'page':undefined"><Search/><span>搜索</span></a><a href="#/sources" :class="{active:parts[0]==='sources'}" :aria-current="parts[0]==='sources'?'page':undefined" title="我的书源"><Globe2/><span>书源管理</span></a><a href="#/import" :class="{active:parts[0]==='import'}" :aria-current="parts[0]==='import'?'page':undefined"><Upload/><span>导入书籍</span></a><template v-if="user.role==='admin'&&adminUnlocked"><p class="nav-caption">管理</p><a href="#/admin" :class="{active:parts[0]==='admin'}" :aria-current="parts[0]==='admin'?'page':undefined"><ShieldCheck/><span>管理控制台</span></a></template></nav><div class="sidebar-bottom"><div class="account"><span class="avatar">{{user.username.slice(0,1).toUpperCase()}}</span><div><strong>{{user.username}}</strong><small>{{user.role==='admin'?'管理员':'普通用户'}}</small></div></div><div class="account-actions"><a href="#/password"><KeyRound :size="16"/>修改密码</a><button :disabled="busy" @click="logout" aria-label="退出登录" title="退出登录"><LogOut :size="17"/></button></div></div></aside>
    <details v-if="!isReader||changingPassword" class="mobile-account-menu">
      <summary aria-label="账户菜单">账户</summary>
      <div class="mobile-account-panel">
        <strong>{{ user.username }}</strong>
        <a href="#/password" @click="($event.currentTarget as HTMLElement).closest('details')?.removeAttribute('open')"><KeyRound :size="16"/>修改密码</a>
        <button :disabled="busy" @click="logout"><LogOut :size="16"/>退出登录</button>
      </div>
    </details>
    <main id="main-content" tabindex="-1" :class="isReader&&!changingPassword?'reader-main':'main-content'">
      <div v-if="error" class="error" role="alert">{{error}}</div><div v-if="notice" class="success" role="status">{{notice}}</div>
      <section v-if="changingPassword" class="narrow"><div class="page-header"><div><h1>修改密码</h1></div></div><form class="panel form-stack" @submit.prevent="changePassword"><label>当前密码<input v-model="currentPassword" type="password" autocomplete="current-password" required/></label><label>新密码<input v-model="newPassword" type="password" autocomplete="new-password" maxlength="72" required/><small>10–72 字节</small></label><label>确认新密码<input v-model="confirmPassword" type="password" autocomplete="new-password" maxlength="72" required/></label><button class="primary" :disabled="busy">{{busy?'保存中…':'更新密码'}}</button></form></section>
      <template v-else>
      <KeepAlive include="SearchView,RankingView" :max="2">
      <LibraryView v-if="parts[0]==='library'||parts[0]==='import'" :key="parts[0]" :import-mode="parts[0]==='import'"/>
      <RankingView v-else-if="parts[0]==='ranking'"/>
      <SearchView v-else-if="parts[0]==='search'"/>
      <BookView v-else-if="parts[0]==='book'&&parts[1]" :key="parts[1]" :book-id="parts[1]"/>
      <ReaderView v-else-if="parts[0]==='read'&&parts[1]" ref="reader" :key="parts[1]" :book-id="parts[1]" :initial-chapter="parts[2]"/>
      <AdminView v-else-if="parts[0]==='sources'||(parts[0]==='admin'&&user.role==='admin'&&adminUnlocked)" :key="parts[0]" :current-user="user" :sources-only="parts[0]==='sources'"/>
      <section v-else class="empty"><BookOpen :size="40"/><h1>页面不存在</h1><a class="button primary" href="#/library">回到书架</a></section>
      </KeepAlive>
      </template>
    </main>
  </div>
  <ConfirmModal />
</template>
