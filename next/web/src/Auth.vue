<script setup lang="ts">
import HomeScreen from './HomeScreen.vue'
import { computed, onMounted, ref } from 'vue'
import { NButton, NCheckbox, NInput } from 'naive-ui'
import { ArrowLeft, Stamp } from '@lucide/vue'
import { api, demoSession, preview, user, siteName } from './core'

type Step = 'login' | 'register' | 'recover' | 'reset'
const emit = defineEmits<{ 'signed-in': [] }>()
const step = ref<Step>('login')
const titles = { login: '登录工作空间', register: '注册账号', recover: '找回密码', reset: '设置新密码' }
const actions = { login: '登录', register: '提交注册', recover: '发送重置链接', reset: '保存新密码' }
const username = ref(''), password = ref(''), confirm = ref(''), email = ref(''), invite = ref('')
const token = ref(''), remember = ref(false), demo = ref(false), registrationOpen = ref(preview)
const mailReady = ref(false), busy = ref(false), error = ref(''), notice = ref('')
const choosePassword = computed(() => step.value === 'register' || step.value === 'reset')
const local = computed(() => demo.value || preview)

function change(next: Step) {
  step.value = next
  password.value = confirm.value = invite.value = token.value = ''
  notice.value = error.value = ''
}

onMounted(async () => {
  if (preview) return
  if (location.pathname === '/password-reset') {
    const params = new URLSearchParams(location.hash.slice(1))
    const code = params.get('token')
    if (code) {
      change('reset')
      username.value = params.get('account') || ''
      token.value = code
      history.replaceState(null, '', '/')
    }
  }
  try {
    const site = await api('site')
    siteName.value=site.site_name||siteName.value
    demo.value = site.demo === true
    mailReady.value = site.password_reset_enabled === true
    registrationOpen.value = (await api('register')).registration_open === true
  } catch {
    error.value = '无法读取站点信息，请检查服务连接。'
  }
})

function sample(admin: boolean) {
  username.value = admin ? 'admin' : preview ? 'member' : 'demo'
  password.value = preview ? '' : admin ? 'Local1234!' : 'Demo1234!'
  remember.value = false
  error.value = notice.value = ''
}

async function submit() {
  if (busy.value) return
  notice.value = error.value = ''
  const name = username.value.trim()
  if (!name) { error.value = '请填写账号。'; return }
  if (step.value === 'login' && !preview && !password.value) { error.value = '请输入密码。'; return }
  if (choosePassword.value) {
    const value = password.value
    const groups = [/\p{Lu}/u, /\p{Ll}/u, /\p{Nd}/u, /[\p{P}\p{S}]/u].filter(re => re.test(value)).length
    if ([...value].length < 8 || new TextEncoder().encode(value).length > 72 || groups < 2 || /\p{C}/u.test(value)) {
      error.value = '密码至少 8 位，最多 72 字节，需包含大写字母、小写字母、数字、符号中的两类。'
      return
    }
    if (password.value !== confirm.value) { error.value = '两次输入的密码不一致。'; return }
  }
  busy.value = true
  try {
    if (step.value === 'login') {
      if (preview) user.value = demoSession(name === 'admin')
      else await api('auth', { username: name, password: password.value, remember_browser: remember.value })
      password.value = ''
      emit('signed-in')
    } else if (step.value === 'register') {
      if (!/^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,63}$/.test(name)) throw Error('账号需为 3–64 位，限字母、数字、点、下划线或短横线，首位为字母或数字。')
      if (!registrationOpen.value && !invite.value.trim()) throw Error('站点尚未开放公开注册，请填写邀请码。')
      const result = preview ? null : await api('register', {
        username: name, password: password.value, email: email.value.trim(),
        display_name: name.slice(0, 32), invite: invite.value.trim()
      })
      change('login')
      notice.value = preview ? '离线预览已完成，未创建账号。' : result.status === 'active'
        ? '账号已开通，请登录。' : '注册申请已提交，管理员审核通过后即可登录。'
    } else if (step.value === 'recover') {
      const result = preview ? { demo_token: 'preview' } : await api('password-reset', { action: 'request', identifier: name })
      if (result.demo_token && local.value) {
        change('reset')
        token.value = result.demo_token
        notice.value = '已模拟打开重置链接，未发送邮件。'
      } else notice.value = result.message
    } else {
      if (!preview) await api('password-reset', { action: 'confirm', identifier: name, token: token.value,
        new_password: password.value, new_password_confirm: confirm.value })
      change('login')
      notice.value = preview ? '离线预览已完成，未修改密码。' : '密码已重置，请使用新密码登录。'
    }
  } catch (e) {
    error.value = (e as Error).message
  } finally { busy.value = false }
}
</script>

<template>
  <main class="auth">
    <form class="panel auth-card" @submit.prevent="submit">
      <div class="brand"><span class="brandmark"><Stamp /></span><div class="brand-title"><b>{{siteName}}</b><small>Postmark Ledger</small></div>
        <small v-if="local" class="environment">{{ preview ? '离线预览' : '本机演示' }}</small>
      </div>
      <div class="heading">
        <h1>{{ titles[step] }}</h1>
        <small v-if="step === 'register'">{{ registrationOpen ? '注册后由管理员审核，有邀请码可直接开通。' : '目前仅支持邀请注册。' }}</small>
        <small v-else-if="step === 'recover'">{{ local ? '使用演示账号 demo 体验重置流程，不会发送邮件。'
          : mailReady ? '重置链接将发送到已验证邮箱，15 分钟内有效。' : '本站暂未启用重置邮件，请联系管理员。' }}</small>
      </div>
      <div class="fields">
        <label>{{ step === 'register' ? '账号' : '账号或已验证邮箱' }}
          <n-input v-model:value="username" :disabled="busy" autocomplete="username"
            :placeholder="step === 'register' ? '3–64 位，以字母或数字开头' : '输入用户名或邮箱'" />
        </label>
        <label v-if="step === 'register'">邮箱（选填）
          <n-input v-model:value="email" :disabled="busy" autocomplete="email" placeholder="用于验证和找回密码" :input-props="{type: 'email'}" />
        </label>
        <label v-if="step !== 'recover'">{{ step === 'reset' ? '新密码' : '密码' }}
          <n-input v-model:value="password" :disabled="busy" type="password" show-password-on="click"
            :autocomplete="choosePassword ? 'new-password' : 'current-password'"
            :placeholder="choosePassword ? '至少 8 位，包含两类字符' : preview ? '离线预览无需密码' : '输入密码'" />
        </label>
        <label v-if="choosePassword">确认密码
          <n-input v-model:value="confirm" :disabled="busy" type="password" show-password-on="click"
            autocomplete="new-password" placeholder="再次输入密码" />
        </label>
        <label v-if="step === 'register'">邀请码{{ registrationOpen ? '（选填）' : '' }}
          <n-input v-model:value="invite" :disabled="busy" autocomplete="off" placeholder="输入邀请码" />
        </label>
        <div v-if="step === 'login'" class="options">
          <n-checkbox v-model:checked="remember" :disabled="preview || busy">记住我 30 天</n-checkbox>
          <button type="button" :disabled="busy" @click="change('recover')">忘记密码？</button>
        </div>
      </div>
      <p v-if="error" class="danger" role="alert">{{ error }}</p>
      <p v-if="notice" class="success" role="status">{{ notice }}</p>
      <n-button type="primary" attr-type="submit" block :loading="busy" :disabled="step === 'recover' && !mailReady && !local">
        {{ local && step === 'recover' ? '模拟打开重置链接' : actions[step] }}
      </n-button>
      <div class="switch">
        <template v-if="step === 'login'">还没有账号？<button type="button" :disabled="busy" @click="change('register')">注册账号</button></template>
        <button v-else type="button" :disabled="busy" @click="change('login')"><ArrowLeft /> 返回登录</button>
      </div>
      <HomeScreen v-if="step==='login'" login/>
      <div v-if="local" class="examples">
        <small>{{ preview ? '仅预览页面，不会提交数据。' : '服务重启后演示数据清空。' }}请勿填写真实资料。</small>
        <div v-if="step === 'login'" class="samples">
          <button type="button" :disabled="busy" @click="sample(false)">填入成员账号</button>
          <button type="button" :disabled="busy" @click="sample(true)">填入管理员账号</button>
        </div>
      </div>
    </form>
  </main>
</template>

<style scoped>
.auth{width:100%;max-width:none}
.auth-card{width:min(416px,100%);gap:20px;padding:32px;box-shadow:0 10px 40px #26356b08,var(--shade)}
.heading,.fields,.examples{display:grid;gap:8px;min-width:0}
.fields{gap:15px}
.brand-title{display:grid;gap:2px;line-height:1.2;min-width:0}
.brand-title b{overflow:hidden;white-space:nowrap;text-overflow:ellipsis;letter-spacing:1px}
.brand-title small{font-size:11px;letter-spacing:.3px;line-height:1.2}
.environment{flex-shrink:0;margin-left:auto;padding:2px 9px;background:var(--tint);border-radius:6px;color:var(--blue);font-size:12px}
.options,.samples,.switch{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:13px}
.switch{justify-content:center;color:var(--muted)}
.switch svg{width:14px}
.switch button,.options button,.samples button{color:var(--blue);font-weight:550;min-height:24px}
.switch button:hover,.options button:hover,.samples button:hover{text-decoration:underline}
.examples{padding-top:15px;border-top:1px solid var(--line)}
.samples{justify-content:flex-start;gap:18px}
.success,.danger{line-height:1.65;font-size:13px;overflow-wrap:anywhere}
.success{color:var(--blue)}
@media(max-width:480px){.auth{padding:14px}.auth-card{padding:24px 20px;gap:18px}.options,.samples{flex-wrap:wrap}}
</style>
