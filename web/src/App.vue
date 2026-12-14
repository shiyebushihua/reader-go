<script setup lang="ts">
import {
  ref,
  computed,
  onMounted,
  onUnmounted,
  watch,
  defineAsyncComponent,
  nextTick,
  h,
  type Component,
} from 'vue'
import { UserRound, ChevronRight, HardDrive } from 'lucide-vue-next'
import { flushPending } from './progressQueue'
import { bindOffline, clearOffline, restoreOffline, offlineOnly } from './offline'
import { shellStatus, updateReady, applyUpdate } from './offlineShell'
const localOwner = ref('')
async function identify() {
  const account = await api<User>('/auth/me')
  if (account.status === 'active' && !account.mustChangePassword) await bindOffline(account.id)
  else clearOffline()
  user.value = account
}
import {
  BookOpen,
  Library,
  Search,
  Upload,
  Globe2,
  ShieldCheck,
  LogOut,
  KeyRound,
  ArrowRight,
  AlertCircle,
  LoaderCircle,
  Eye,
  EyeOff,
  Flame,
} from 'lucide-vue-next'
import { api, ApiError, message } from './api'
import type { User, SystemUpdateInfo } from './types'
import { usernamePattern, usernameError, passwordError } from './validation'
import ConfirmModal from './components/ConfirmModal.vue'
import AppearanceControl from './components/AppearanceControl.vue'
import UpdateBell from './components/UpdateBell.vue'

// Keep primary tabs ready so navigation never swaps through an empty async placeholder.
import LibraryView from './components/LibraryView.vue'
import RankingView from './components/RankingView.vue'
import SearchView from './components/SearchView.vue'
import { invalidateShelf } from './stores/library'
import BookView from './components/BookView.vue'
import ReaderView from './components/ReaderView.vue'

// Cache only the shelf, never the upload form that shares LibraryView.
const ShelfTab = { name: 'ShelfTab', render: () => h(LibraryView, { importMode: false }) }

function page<T extends Component>(loader: () => Promise<{ default: T }>) {
  return defineAsyncComponent<T>({
    loader,
    loadingComponent: () => h('div', { class: 'empty', role: 'status' }, '页面加载中…'),
    errorComponent: () =>
      h('section', { class: 'empty', role: 'alert' }, [
        h('p', '页面加载失败，请检查网络连接。'),
        h('button', { class: 'primary', onClick: () => location.reload() }, '重新加载'),
      ]),
  })
}
const profileTop = ref(0)
const AdminView = page(() => import('./components/AdminView.vue'))

const user = ref<User | null>(null),
  starting = ref(true),
  setup = ref(false),
  startupError = ref(''),
  error = ref(''),
  notice = ref(''),
  busy = ref(false)
const appVersion = ref('0.0.40'),
  adminUnlocked = ref(sessionStorage.getItem('reader_admin_unlocked') === 'true')
const updateInfo = ref<SystemUpdateInfo | null>(null),
  checkingUpdate = ref(false),
  dismissedUpdateVersion = ref(localStorage.getItem('reader_dismissed_update_version') || '')
const hasUnreadUpdate = computed(
  () =>
    Boolean(updateInfo.value?.hasUpdate && updateInfo.value.latestVersion) &&
    dismissedUpdateVersion.value !== updateInfo.value?.latestVersion
)
async function checkSystemUpdate(force = false) {
  if (!user.value || offlineOnly.value || checkingUpdate.value) return
  checkingUpdate.value = true
  try {
    const res = await api<SystemUpdateInfo>(force ? '/system/update?refresh=1' : '/system/update')
    updateInfo.value = res
  } catch {
    /* Silent background check: never interrupt reading or offline mode */
  } finally {
    checkingUpdate.value = false
  }
}
function dismissUpdateVersion(ver: string) {
  dismissedUpdateVersion.value = ver
  try {
    localStorage.setItem('reader_dismissed_update_version', ver)
  } catch {
    /* ignore storage quota errors */
  }
}
watch(
  () => Boolean(user.value && user.value.status === 'active' && !user.value.mustChangePassword && !offlineOnly.value),
  (ready) => {
    if (ready && !updateInfo.value) void checkSystemUpdate(false)
  }
)
let versionClicks: number[] = []
function onVersionClick(e?: KeyboardEvent | MouseEvent) {
  if (e && 'repeat' in e && (e as KeyboardEvent).repeat) return
  const now = Date.now()
  versionClicks = versionClicks.filter((t) => now - t < 3000)
  versionClicks.push(now)
  if (versionClicks.length >= 5) {
    versionClicks = []
    if (user.value?.role === 'admin') {
      adminUnlocked.value = true
      sessionStorage.setItem('reader_admin_unlocked', 'true')
      notice.value = '已解锁管理控制台权限'
    } else if (user.value) {
      error.value = '当前账号非管理员，无权开启管理控制台'
    }
  }
}
const username = ref(''),
  password = ref(''),
  setupToken = ref(''),
  showPassword = ref(false),
  showToken = ref(false),
  currentPassword = ref(''),
  newPassword = ref(''),
  confirmPassword = ref('')
const route = ref(location.hash.slice(1) || '/library'),
  reader = ref<{ canLeave(): Promise<boolean> } | null>(null)
const parts = computed(() => route.value.split('?')[0].split('/').filter(Boolean)),
  isReader = computed(() => parts.value[0] === 'read'),
  changingPassword = computed(() => user.value?.mustChangePassword || parts.value[0] === 'password')
const titles: Record<string, string> = { library:'书架', read:'阅读', book:'书籍详情', search:'搜索', ranking:'榜单', profile:'我的', import:'导入书籍', admin:'管理', password:'修改密码', sources:'书源' }
watch([parts,user,localOwner], () => {
  document.title = user.value || localOwner.value ? `${titles[parts.value[0]] || '书架'} · 阅间` : '阅间'
}, { immediate:true })
let routing = false
async function syncRoute() {
  if (routing) return
  const next = location.hash.slice(1) || '/library'
  if (next === route.value) return
  if (reader.value && !(await reader.value.canLeave())) {
    routing = true
    location.hash = route.value
    setTimeout(() => (routing = false), 0)
    return
  }
  if (parts.value[0] === 'profile') profileTop.value = window.scrollY
  if (['book', 'read'].includes(parts.value[0])) invalidateShelf()
  window.dispatchEvent(new Event('before-route-change'))
  route.value = next
  error.value = ''
  notice.value = ''
  // Cached tabs restore their own position on activation, before paint.
  if (parts.value[0] === 'profile') {
    await nextTick()
    window.scrollTo({ top: profileTop.value, behavior: 'instant' })
  } else if (!['ranking', 'search'].includes(parts.value[0])) {
    window.scrollTo({ top: 0, behavior: 'instant' })
  }
}

const tabs = [
  { path: 'library', label: '书架', icon: Library },
  { path: 'ranking', label: '榜单', icon: Flame },
  { path: 'search', label: '搜索', icon: Search },
  { path: 'profile', label: '我的', icon: UserRound },
]
const activeTab = computed(() =>
  ['profile', 'password', 'import', 'sources', 'admin'].includes(parts.value[0])
    ? 'profile'
    : parts.value[0] === 'book'
      ? 'library'
      : parts.value[0]
)

// The reader owns progress while mounted, including during a pending leave guard.
function syncProgress() {
  if (!user.value || isReader.value || changingPassword.value || location.hash.startsWith('#/read/'))
    return
  void flushPending(user.value.id).catch(() => {
    /* Retry on the next online event. */
  })
}
watch([user, isReader, changingPassword], syncProgress, { flush: 'post' })

watch(
  () => !!user.value && isReader.value && !changingPassword.value,
  (reading) => {
    if (!reading) return
    for (const href of [
      'https://fonts.googleapis.com/css2?family=Noto+Serif+SC:wght@400;600;700&family=Noto+Sans+SC:wght@400;500;600&display=swap',
      'https://cdn.jsdelivr.net/npm/lxgw-wenkai-webfont@1.7.0/style.css',
    ]) {
      const link = document.createElement('link')
      link.rel = 'stylesheet'
      link.href = href
      document.head.append(link)
    }
  },
  { once: true }
)
async function reconnect() {
  const previous = localOwner.value
  if (!previous) return syncProgress()
  try {
    const account = await api<User>('/auth/me')
    if (localOwner.value !== previous) return
    if (reader.value && !(await reader.value.canLeave())) return
    if (localOwner.value !== previous) return
    if (account.id !== previous || account.status !== 'active' || account.mustChangePassword) {
      expired()
      return
    }
    window.dispatchEvent(new Event('user-logged-out'))
    bindOffline(account.id)
    localOwner.value = ''
    user.value = account
  } catch (e) {
    if (localOwner.value === previous && e instanceof ApiError && [401, 403].includes(e.status)) expired()
  }
}
onMounted(() => window.addEventListener('online', reconnect))
onUnmounted(() => window.removeEventListener('online', reconnect))
function expired() {
  clearOffline()
  localOwner.value = ''
  user.value = null
  updateInfo.value = null
  adminUnlocked.value = false
  sessionStorage.removeItem('reader_admin_unlocked')
  error.value = '登录已过期，请重新登录。'
}
async function initialize() {
  starting.value = true
  if (localOwner.value) {
    window.dispatchEvent(new Event('user-logged-out'))
    localOwner.value = ''
    offlineOnly.value = false
  }
  startupError.value = ''
  try {
    const [setupRes, sys] = await Promise.all([
      api<{ required: boolean }>('/setup'),
      api<{ version?: string }>('/system/info').catch(() => null),
    ])
    setup.value = setupRes.required
    if (setup.value) clearOffline()
    if (sys?.version) appVersion.value = sys.version
    if (!setup.value) {
      try {
        await identify()
      } catch (e) {
        if (e instanceof ApiError && [401, 403].includes(e.status)) clearOffline()
        if (!(e instanceof ApiError && e.status === 401)) throw e
      }
    }
  } catch (e) {
    if (e instanceof ApiError && e.status === 0) localOwner.value = await restoreOffline()
    if (!localOwner.value) startupError.value = message(e)
  } finally {
    starting.value = false
  }
}
async function authenticate() {
  error.value = usernameError(username.value) || (setup.value ? passwordError(password.value) : '')
  if (error.value) return
  busy.value = true
  notice.value = ''
  try {
    if (setup.value) {
      await api('/setup', 'POST', {
        username: username.value,
        password: password.value,
        setupToken: setupToken.value,
      })
      setup.value = false
      setupToken.value = ''
      password.value = ''
      notice.value = '管理员已创建，请使用刚设置的密码登录。'
    } else {
      await api('/auth/login', 'POST', { username: username.value, password: password.value })
      clearOffline()
      try {
        await identify()
      } catch (e) {
        if (e instanceof ApiError && e.status === 401)
          throw new Error(
            '登录成功但浏览器未能保持会话。请确认允许本站 Cookie，并请管理员检查 HTTPS 与安全 Cookie 配置。'
          )
        throw e
      }
      password.value = ''
      location.hash = '/library'
    }
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
async function logout() {
  if (reader.value && !(await reader.value.canLeave())) return
  busy.value = true
  error.value = ''
  try {
    await api('/auth/logout', 'POST')
    clearOffline()
    user.value = null
    updateInfo.value = null
    adminUnlocked.value = false
    sessionStorage.removeItem('reader_admin_unlocked')
    window.dispatchEvent(new Event('user-logged-out'))
    route.value = '/library'
    location.hash = '/library'
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
async function changePassword() {
  error.value = passwordError(newPassword.value)
  notice.value = ''
  if (error.value) return
  if (newPassword.value !== confirmPassword.value) {
    error.value = '两次输入的新密码不一致。'
    return
  }
  busy.value = true
  try {
    await api('/auth/password', 'PUT', {
      currentPassword: currentPassword.value,
      newPassword: newPassword.value,
    })
    await identify()
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    notice.value = '密码已更新。'
    location.hash = '/library'
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
onMounted(() => {
  history.scrollRestoration = 'manual'
  initialize()
  window.addEventListener('hashchange', syncRoute)
  window.addEventListener('session-expired', expired)
})
onUnmounted(() => {
  window.removeEventListener('hashchange', syncRoute)
  window.removeEventListener('session-expired', expired)
})
function skipToMain() {
  const main = document.getElementById('main-content')
  main?.focus()
  main?.scrollIntoView({ block: 'start' })
}
</script>
<template>
  <a class="skip-link" href="#main-content" @click.prevent="skipToMain">跳至主要内容</a>
  <div v-if="!isReader && (updateReady || shellStatus)" class="success" role="status">
    {{ updateReady ? '新版已就绪，关闭其他阅间页面后更新。' : shellStatus }}
    <button v-if="updateReady" class="text-button" @click="applyUpdate">更新并刷新</button>
    <button v-else class="text-button" @click="shellStatus = ''">关闭</button>
  </div>
  <div v-if="starting" class="startup" role="status">
    <BookOpen :size="40" />
    <h1>阅间</h1>
    <p>
      <LoaderCircle class="spin" />
      正在加载…
    </p>
  </div>
  <div v-else-if="startupError" class="startup">
    <AlertCircle :size="40" />
    <h1>无法连接服务</h1>
    <p class="error" role="alert">{{ startupError }}</p>
    <button class="primary" @click="initialize">重新连接</button>
  </div>
  <main v-else-if="offlineOnly && localOwner" id="main-content" :class="isReader ? 'reader-main' : 'main-content'" tabindex="-1">
    <ReaderView v-if="isReader && parts[1]" ref="reader" :key="parts[1]" :user-id="localOwner"
      :book-id="parts[1]" :initial-chapter="parts[2]" />
    <template v-else>
      <div class="success" role="status">离线模式 · 仅本机书架与缓存正文
        <a href="#/library">书架</a> · <a href="#/library?cache=1">本机缓存</a>
        <button class="text-button" @click="initialize">重新连接</button>
        <button class="text-button" @click="clearOffline(); localOwner = ''; startupError = '已清除本机阅读缓存，联网后请退出服务器会话。'">清除本机阅读缓存</button>
      </div>
      <BookView v-if="parts[0] === 'book' && parts[1]" :key="parts[1]" :book-id="parts[1]" />
      <LibraryView v-else :import-mode="false" />
    </template>
  </main>
  <main v-else-if="!user" id="main-content" tabindex="-1" class="auth-layout">
    <section class="auth-story">
      <div class="brand-badge-container">
        <a class="brand" href="#/library">
          <span class="brand-symbol"><BookOpen /></span>
          <span>
            阅间
            <small>READER GO</small>
          </span>
        </a>
        <span
          class="app-version-tag"
          role="button"
          tabindex="0"
          :title="'v' + appVersion"
          @click.stop.prevent="onVersionClick"
          @keydown.enter.stop.prevent="onVersionClick"
          @keydown.space.stop.prevent="onVersionClick"
        >
          v{{ appVersion }}
        </span>
      </div>
      <div class="auth-quote">
        <h1>阅间</h1>
        <p>轻量自托管在线阅读空间。专注排版细节、极速流式搜书与离线畅读。</p>
        <div class="auth-highlights">
          <span>多主题沉浸排版</span>
          <span>多源流式检索</span>
          <span>离线缓存同步</span>
        </div>
      </div>
    </section>
    <section class="auth-form-wrap">
      <form class="auth-form" @submit.prevent="authenticate">
        <AppearanceControl />
        <div class="auth-form-head">
          <h2>{{ setup ? '初始化管理员' : '欢迎回来' }}</h2>
          <p class="muted">
            {{ setup ? '首次启动需创建管理员账号以开启阅读服务' : '登录你的个人书架与阅读进度' }}
          </p>
        </div>
        <div v-if="error" class="error" role="alert">{{ error }}</div>
        <div v-if="notice" class="success" role="status">{{ notice }}</div>
        <label>
          用户名
          <input
            v-model.trim="username"
            autocomplete="username"
            required
            minlength="3"
            maxlength="32"
            :pattern="usernamePattern"
            title="3–32 位字母、数字、下划线或连字符"
            placeholder="输入用户名"
          />
        </label>
        <label>
          密码
          <span class="input-with-toggle">
            <input
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              :autocomplete="setup ? 'new-password' : 'current-password'"
              required
              maxlength="72"
              placeholder="输入密码"
            />
            <button
              type="button"
              class="input-toggle-btn"
              :aria-label="showPassword ? '隐藏密码' : '显示密码'"
              @click="showPassword = !showPassword"
            >
              <EyeOff v-if="showPassword" :size="16" />
              <Eye v-else :size="16" />
            </button>
          </span>
        </label>
        <label v-if="setup">
          初始化令牌
          <span class="input-with-toggle">
            <input
              v-model="setupToken"
              :type="showToken ? 'text' : 'password'"
              autocomplete="off"
              required
              placeholder="输入服务端 READER_SETUP_TOKEN"
            />
            <button
              type="button"
              class="input-toggle-btn"
              :aria-label="showToken ? '隐藏令牌' : '显示令牌'"
              @click="showToken = !showToken"
            >
              <EyeOff v-if="showToken" :size="16" />
              <Eye v-else :size="16" />
            </button>
          </span>
        </label>
        <button class="primary wide" :disabled="busy">
          <LoaderCircle v-if="busy" class="spin" />
          {{ busy ? '请稍候…' : setup ? '创建管理员' : '登录' }}
          <ArrowRight v-if="!busy" :size="18" />
        </button>
      </form>
    </section>
  </main>
  <div v-else :class="['app-layout', { 'reading-layout': isReader && !changingPassword }]">
    <aside v-if="!isReader || changingPassword" class="sidebar">
      <div class="brand-badge-container">
        <a class="brand" href="#/library">
          <span class="brand-symbol"><BookOpen /></span>
          <span>
            阅间
            <small>READER GO</small>
          </span>
        </a>
        <div class="sidebar-version-tools">
          <span
            class="app-version-tag"
            role="button"
            tabindex="0"
            :title="'v' + appVersion"
            @click.stop.prevent="onVersionClick"
            @keydown.enter.stop.prevent="onVersionClick"
            @keydown.space.stop.prevent="onVersionClick"
          >
            v{{ appVersion }}
          </span>
          <UpdateBell
            :app-version="appVersion"
            :info="updateInfo"
            :checking="checkingUpdate"
            :dismissed-version="dismissedUpdateVersion"
            :is-admin="user.role === 'admin'"
            @refresh="checkSystemUpdate(true)"
            @dismiss="dismissUpdateVersion"
          />
        </div>
      </div>
      <p class="nav-caption">阅读</p>
      <nav aria-label="主要导航">
        <a
          href="#/library"
          :class="{ active: parts[0] === 'library' }"
          :aria-current="parts[0] === 'library' ? 'page' : undefined"
        >
          <Library />
          <span>书架</span>
        </a>
        <a
          href="#/ranking"
          :class="{ active: parts[0] === 'ranking' }"
          :aria-current="parts[0] === 'ranking' ? 'page' : undefined"
        >
          <Flame />
          <span>排行榜</span>
        </a>
        <a
          href="#/search"
          :class="{ active: parts[0] === 'search' }"
          :aria-current="parts[0] === 'search' ? 'page' : undefined"
        >
          <Search />
          <span>搜索</span>
        </a>
        <a
          href="#/sources"
          :class="{ active: parts[0] === 'sources' }"
          :aria-current="parts[0] === 'sources' ? 'page' : undefined"
          title="我的书源"
        >
          <Globe2 />
          <span>书源管理</span>
        </a>
        <a
          href="#/import"
          :class="{ active: parts[0] === 'import' }"
          :aria-current="parts[0] === 'import' ? 'page' : undefined"
        >
          <Upload />
          <span>导入书籍</span>
        </a>
        <template v-if="user.role === 'admin'">
          <p class="nav-caption">管理</p>
          <a
            href="#/admin"
            :class="{ active: parts[0] === 'admin' }"
            :aria-current="parts[0] === 'admin' ? 'page' : undefined"
          >
            <ShieldCheck />
            <span>管理控制台</span>
          </a>
        </template>
      </nav>
      <div class="sidebar-bottom">
        <a class="account" href="#/profile">
          <span class="avatar">{{ user.username.slice(0, 1).toUpperCase() }}</span>
          <div>
            <strong>{{ user.username }}</strong>
            <small>{{ user.role === 'admin' ? '管理员' : '普通用户' }}</small>
          </div>
        </a>
        <div class="account-actions">
          <a href="#/password">
            <KeyRound :size="16" />
            修改密码
          </a>
          <button :disabled="busy" @click="logout" aria-label="退出登录" title="退出登录">
            <LogOut :size="17" />
          </button>
        </div>
      </div>
    </aside>
    <nav v-if="!isReader && !user.mustChangePassword" class="bottom-nav" aria-label="主要导航">
      <a
        v-for="tab in tabs"
        :key="tab.path"
        :href="'#/' + tab.path"
        :aria-current="activeTab === tab.path ? 'page' : undefined"
      >
        <span class="bottom-nav-icon">
          <component :is="tab.icon" :size="22" aria-hidden="true" />
          <span v-if="tab.path === 'profile' && hasUnreadUpdate" class="bottom-nav-dot" aria-hidden="true" />
        </span>
        <span>{{ tab.label }}</span>
      </a>
    </nav>
    <main
      id="main-content"
      tabindex="-1"
      :class="isReader && !changingPassword ? 'reader-main' : 'main-content'"
    >
      <div v-if="error" class="error" role="alert">{{ error }}</div>
      <div v-if="notice" class="success" role="status">{{ notice }}</div>
      <section v-if="changingPassword" class="narrow">
        <div class="page-header">
          <div><h1>修改密码</h1></div>
        </div>
        <form class="panel form-stack" @submit.prevent="changePassword">
          <label>
            当前密码
            <input v-model="currentPassword" type="password" autocomplete="current-password" required />
          </label>
          <label>
            新密码
            <input
              v-model="newPassword"
              type="password"
              autocomplete="new-password"
              maxlength="72"
              required
            />
            <small>10–72 字节</small>
          </label>
          <label>
            确认新密码
            <input
              v-model="confirmPassword"
              type="password"
              autocomplete="new-password"
              maxlength="72"
              required
            />
          </label>
          <button class="primary" :disabled="busy">{{ busy ? '保存中…' : '更新密码' }}</button>
        </form>
      </section>
      <template v-else>
        <KeepAlive include="ShelfTab,SearchView,RankingView" :max="3">
          <ShelfTab v-if="parts[0] === 'library'" />
          <LibraryView v-else-if="parts[0] === 'import'" :import-mode="true" />
          <RankingView v-else-if="parts[0] === 'ranking'" />
          <SearchView v-else-if="parts[0] === 'search'" />
          <BookView v-else-if="parts[0] === 'book' && parts[1]" :key="parts[1]" :book-id="parts[1]" />
          <ReaderView
            v-else-if="parts[0] === 'read' && parts[1]"
            ref="reader"
            :user-id="user.id"
            :key="parts[1]"
            :book-id="parts[1]"
            :initial-chapter="parts[2]"
          />
          <AdminView
            v-else-if="parts[0] === 'sources' || (parts[0] === 'admin' && user.role === 'admin')"
            :key="parts[0]"
            :current-user="user"
            :sources-only="parts[0] === 'sources'"
          />
          <section v-else-if="parts[0] === 'profile'" class="profile-page narrow">
            <header class="page-header">
              <h1>我的</h1>
              <div class="profile-header-tools">
                <button
                  type="button"
                  class="app-version-tag"
                  @click="onVersionClick"
                  @keydown.enter.prevent="onVersionClick"
                  @keydown.space.prevent="onVersionClick"
                >
                  v{{ appVersion }}
                </button>
                <UpdateBell
                  :app-version="appVersion"
                  :info="updateInfo"
                  :checking="checkingUpdate"
                  :dismissed-version="dismissedUpdateVersion"
                  :is-admin="user.role === 'admin'"
                  @refresh="checkSystemUpdate(true)"
                  @dismiss="dismissUpdateVersion"
                />
              </div>
            </header>
            <div class="account">
              <span class="avatar">{{ user.username.slice(0, 1).toUpperCase() }}</span>
              <div>
                <strong>{{ user.username }}</strong>
                <small>{{ user.role === 'admin' ? '管理员' : '普通用户' }}</small>
              </div>
            </div>
            <AppearanceControl expanded />
            <nav class="profile-links" aria-label="书籍管理">
              <a href="#/import">
                <Upload />
                导入书籍
                <ChevronRight />
              </a>
              <a href="#/sources">
                <Globe2 />
                书源管理
                <ChevronRight />
              </a>
              <a href="#/library?cache=1">
                <HardDrive />
                缓存管理
                <ChevronRight />
              </a>
            </nav>
            <nav class="profile-links" aria-label="账号设置">
              <a href="#/password">
                <KeyRound />
                修改密码
                <ChevronRight />
              </a>
              <a v-if="user.role === 'admin'" href="#/admin">
                <ShieldCheck />
                管理控制台
                <ChevronRight />
              </a>
            </nav>
            <button class="wide profile-logout" :disabled="busy" @click="logout">
              <LogOut :size="18" />
              {{ busy ? '正在退出…' : '退出登录' }}
            </button>
          </section>
          <section v-else class="empty">
            <BookOpen :size="40" />
            <h1>页面不存在</h1>
            <a class="button primary" href="#/library">回到书架</a>
          </section>
        </KeepAlive>
      </template>
    </main>
  </div>
  <ConfirmModal />
</template>
