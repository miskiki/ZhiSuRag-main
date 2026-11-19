<template>
  <Teleport to="body">
    <!-- 身份连接舱：登录核验 / 注册创建进度 -->
    <!-- 不用 <transition>：路由跳转卸载组件时 Teleport+Transition 可能遗留 DOM，入场动画由 CSS animation 承担，关闭即瞬时移除 -->
    <div v-if="sceneOpen" class="pod-overlay" role="dialog" aria-modal="true"
        :aria-label="mode === 'register' ? t('identityPod.registerSceneCode') : t('identityPod.sceneCode')"
        @keydown.esc.prevent="onSceneEsc">
        <div class="scene-dialog" :data-state="sceneState" :data-mode="mode"
          :class="{ 'challenge-rejected': sceneState === 'challenge' && challengeRejected }">
          <div class="scene-top">
            <span class="scene-brand" aria-hidden="true">✧</span>
            <span class="scene-code">{{ mode === 'register' ? t('identityPod.registerSceneCode') : t('identityPod.sceneCode') }}</span>
            <span class="scene-tag">{{ mode === 'register' ? t('identityPod.registerSceneTag') : t('identityPod.sceneTag') }}</span>
            <button type="button" class="scene-close" aria-label="×" @click="onSceneEsc">×</button>
          </div>
          <div class="scene-layout">
            <div class="identity-visual" aria-hidden="true">
              <div class="orbital">
                <svg class="orbit-map" viewBox="0 0 320 320" fill="none">
                  <circle cx="160" cy="160" r="146" stroke="currentColor" opacity=".10" />
                  <circle cx="160" cy="160" r="134" stroke="currentColor" opacity=".2" stroke-dasharray="1 7" />
                  <g class="orbit-slow">
                    <ellipse cx="160" cy="160" rx="151" ry="71" stroke="currentColor" opacity=".18" transform="rotate(-36 160 160)" />
                    <circle cx="45" cy="108" r="4" fill="currentColor" opacity=".7" />
                    <circle cx="279" cy="208" r="3" fill="currentColor" opacity=".45" />
                  </g>
                  <g class="orbit-fast">
                    <circle cx="160" cy="160" r="145" stroke="currentColor" stroke-dasharray="65 300" opacity=".65" />
                    <circle cx="160" cy="15" r="3" fill="currentColor" />
                    <path d="M160 2v8m0 300v8M2 160h8m300 0h8" stroke="currentColor" opacity=".6" />
                  </g>
                  <circle class="orbit-pulse" cx="160" cy="160" r="113" stroke="currentColor" opacity=".12" />
                  <path d="M94 66H77v17m149-17h17v17M77 237v17h17m149-17v17h-17" stroke="currentColor" opacity=".45" />
                </svg>
                <div class="identity-card">
                  <div class="identity-avatar" :class="{ 'result-avatar': avatarKind === 'bang' || challengeRejected }">
                    <svg v-if="avatarKind === 'user' && !challengeRejected" class="icon" viewBox="0 0 24 24">
                      <circle cx="12" cy="8" r="3.5" />
                      <path d="M5 20v-2a7 7 0 0 1 14 0v2" />
                    </svg>
                    <svg v-else-if="avatarKind === 'check'" class="icon" viewBox="0 0 24 24">
                      <path d="m5 12 4 4L19 6" />
                    </svg>
                    <template v-else>!</template>
                  </div>
                  <strong>{{ t('identityPod.identityCardName') }}</strong>
                  <small>WENYUAN IDENTITY</small>
                  <div class="card-lines"><i v-for="i in 15" :key="i"></i></div>
                  <div class="card-scan"></div>
                </div>
              </div>
              <div class="orbit-center-label">{{ challengeRejected ? t('identityPod.challengeRejected') : visualLabel }}</div>
              <div class="orbit-subtitle">{{ visualSubtitle }}</div>
              <div class="visual-coordinate"><span>ZHISHU / WENYUAN</span><span>{{ mode === 'register' ? '02 · CREATE' : '01 · ACCESS' }}</span></div>
            </div>
            <div class="scene-content">
              <p class="scene-eyebrow">{{ eyebrow }}</p>
              <h2 ref="sceneTitleRef" tabindex="-1">{{ sceneTitle }}</h2>
              <p class="scene-description">{{ displayDescription }}</p>

              <!-- 步骤时间线：核验/创建进行中 -->
              <div v-show="mode === 'register' && sceneState === 'checking'" class="scene-timeline">
                <ol class="scene-steps">
                  <li v-for="(step, i) in stepItems" :key="i" class="scene-step"
                    :class="{ done: isStepDone(i), active: isStepActive(i), failed: i === failedStep }">
                    <span class="step-dot">{{ dotText(i) }}</span>
                    <span class="step-label">{{ step.label }}</span>
                    <span class="step-caption">{{ step.caption }}</span>
                  </li>
                </ol>
                <div class="scene-progress-label">
                  <span>{{ progressCaption }}</span>
                  <span class="scene-percent">{{ percent }}<small>%</small></span>
                </div>
                <div class="scene-progress" aria-hidden="true"><i :style="{ width: percent + '%' }"></i></div>
              </div>

              <!-- 终态操作 -->
              <div v-if="sceneState === 'challenge'" class="scene-challenge">
                <div class="code-panel">
                  <div class="code-panel-head">
                    <span class="code-label">{{ t('identityPod.codeLabel') }}</span>
                    <button type="button" class="code-refresh" :disabled="codeLoading || codeBusy" @click="loadChallenge()">
                      ↻ {{ t('identityPod.refreshLabel') }}
                    </button>
                  </div>
                  <div class="code-chars">
                    <img v-if="challenge" :src="challenge.image" :alt="t('identityPod.codeLabel')" />
                    <span v-if="challenge" class="code-scan" aria-hidden="true"></span>
                  </div>
                </div>
                <div class="code-inputs" :class="{ shake: challengeRejected }">
                  <input v-for="i in 4" :key="i" :ref="element => setCodeInput(element, i - 1)"
                    :value="codeValues[i - 1]" type="text" :autocomplete="i === 1 ? 'one-time-code' : 'off'"
                    autocapitalize="characters" spellcheck="false" :aria-label="t('identityPod.codeInputAria', { n: i })"
                    :disabled="!challenge || codeBusy" @input="onCodeInput(i - 1, $event)"
                    @focus="selectCodeInput" @keydown="onCodeKeyDown(i - 1, $event)" />
                </div>
                <p class="challenge-message" role="status">
                  {{ challengeError || (codeBusy ? t('auth.loggingIn') : t('identityPod.challengeProgress', { n: filledCount })) }}
                </p>
                <div class="challenge-actions">
                  <button type="button" class="pod-inline" :disabled="codeBusy" @click="onSceneEsc">
                    {{ t('identityPod.challengeCancel') }}
                  </button>
                </div>
              </div>

              <div v-show="sceneState === 'success' || sceneState === 'error'" class="scene-actions">
                <button type="button" class="pod-primary" @click="primaryAction?.()">{{ primaryLabel }}</button>
                <button v-if="secondaryVisible" type="button" class="pod-inline pod-inline--center" @click="secondaryAction?.()">{{ secondaryLabel }}</button>
              </div>
            </div>
          </div>
          <div class="scene-footer">
            <span>
              <svg class="icon" viewBox="0 0 24 24"><rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></svg>
              {{ t('identityPod.footerNote') }}
            </span>
            <span>{{ t('identityPod.footerSlogan') }}</span>
          </div>
        </div>
      </div>

    <!-- 注册两步弹窗：CREATE / 创建知识身份 -->
    <div v-if="registerOpen" class="pod-overlay" role="dialog" aria-modal="true"
        :aria-label="t('identityPod.registerSceneCode')" @keydown.esc.prevent="onRegisterEsc">
        <div class="scene-dialog registration">
          <div class="scene-top">
            <span class="scene-brand" aria-hidden="true">✧</span>
            <span class="scene-code">{{ t('identityPod.registerSceneCode') }}</span>
            <span class="scene-tag">{{ t('identityPod.registerSceneTag') }}</span>
            <button type="button" class="scene-close" aria-label="×" @click="onRegisterEsc">×</button>
          </div>
          <div class="scene-layout">
            <div class="identity-visual" aria-hidden="true">
              <div class="orbital">
                <svg class="orbit-map" viewBox="0 0 320 320" fill="none">
                  <circle cx="160" cy="160" r="146" stroke="currentColor" opacity=".10" />
                  <circle cx="160" cy="160" r="134" stroke="currentColor" opacity=".2" stroke-dasharray="1 7" />
                  <g class="orbit-slow">
                    <ellipse cx="160" cy="160" rx="151" ry="71" stroke="currentColor" opacity=".18" transform="rotate(-36 160 160)" />
                    <circle cx="45" cy="108" r="4" fill="currentColor" opacity=".7" />
                    <circle cx="279" cy="208" r="3" fill="currentColor" opacity=".45" />
                  </g>
                  <g class="orbit-fast">
                    <circle cx="160" cy="160" r="145" stroke="currentColor" stroke-dasharray="65 300" opacity=".65" />
                    <circle cx="160" cy="15" r="3" fill="currentColor" />
                    <path d="M160 2v8m0 300v8M2 160h8m300 0h8" stroke="currentColor" opacity=".6" />
                  </g>
                  <circle class="orbit-pulse" cx="160" cy="160" r="113" stroke="currentColor" opacity=".12" />
                  <path d="M94 66H77v17m149-17h17v17M77 237v17h17m149-17v17h-17" stroke="currentColor" opacity=".45" />
                </svg>
                <div class="identity-card">
                  <div class="identity-avatar">
                    <svg class="icon" viewBox="0 0 24 24">
                      <circle cx="12" cy="8" r="3.5" />
                      <path d="M5 20v-2a7 7 0 0 1 14 0v2" />
                    </svg>
                  </div>
                  <strong>{{ t('identityPod.identityCardName') }}</strong>
                  <small>WENYUAN IDENTITY</small>
                  <div class="card-lines"><i v-for="i in 15" :key="i"></i></div>
                  <div class="card-scan"></div>
                </div>
              </div>
              <div class="orbit-center-label">A NEW BEGINNING</div>
              <div class="orbit-subtitle">{{ t('identityPod.visualSubtitleCreate') }}</div>
              <div class="visual-coordinate"><span>ZHISHU / WENYUAN</span><span>02 · CREATE</span></div>
            </div>
            <div class="scene-content">
              <p class="scene-eyebrow">{{ t('identityPod.regEyebrow') }}</p>
              <h2 ref="registerTitleRef" tabindex="-1">{{ t('identityPod.regTitle') }}</h2>
              <p class="scene-description">{{ t('identityPod.regDesc') }}</p>
              <div class="register-steps">
                <span :class="{ active: regStep === 1 }">{{ t('identityPod.regStep1') }}</span>
                <i></i>
                <span :class="{ active: regStep === 2 }">{{ t('identityPod.regStep2') }}</span>
              </div>
              <div v-if="invite" class="invite-banner">
                <svg class="invite-banner__icon" viewBox="0 0 24 24"><path d="M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.5 1.5" /><path d="M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7L12.5 19" /></svg>
                <div>
                  <div class="invite-banner__title">{{ t('inviteRegister.bannerTitle', { tenant: invite.tenant_name || '' }) }}</div>
                  <div class="invite-banner__hint">{{ t('inviteRegister.bannerHint') }}</div>
                </div>
              </div>
              <form novalidate @submit.prevent="onRegisterSubmit">
                <div v-show="regStep === 1">
                  <div class="pod-field">
                    <label class="pod-field-label" for="pod-reg-username">{{ t('auth.username') }}</label>
                    <div class="pod-input-wrap">
                      <svg class="icon" viewBox="0 0 24 24"><circle cx="12" cy="8" r="3.5" /><path d="M5 20v-2a7 7 0 0 1 14 0v2" /></svg>
                      <input id="pod-reg-username" ref="regUsernameRef" v-model="regForm.username" type="text"
                        autocomplete="username" maxlength="20" :placeholder="t('auth.usernamePlaceholder')" />
                    </div>
                  </div>
                  <div class="pod-field">
                    <label class="pod-field-label" for="pod-reg-email">{{ t('auth.email') }}</label>
                    <div class="pod-input-wrap">
                      <svg class="icon" viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></svg>
                      <input id="pod-reg-email" ref="regEmailRef" v-model="regForm.email" type="text" inputmode="email"
                        autocomplete="email" maxlength="100" :placeholder="t('auth.emailPlaceholder')" />
                    </div>
                  </div>
                </div>
                <div v-show="regStep === 2">
                  <div class="pod-field">
                    <label class="pod-field-label" for="pod-reg-pass">{{ t('auth.password') }}</label>
                    <div class="pod-input-wrap">
                      <svg class="icon" viewBox="0 0 24 24"><rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></svg>
                      <input id="pod-reg-pass" ref="regPassRef" v-model="regForm.password" type="password"
                        autocomplete="new-password" maxlength="32" :placeholder="t('auth.passwordPlaceholder')" />
                    </div>
                  </div>
                  <div class="pod-field">
                    <label class="pod-field-label" for="pod-reg-confirm">{{ t('auth.confirmPassword') }}</label>
                    <div class="pod-input-wrap">
                      <svg class="icon" viewBox="0 0 24 24"><rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></svg>
                      <input id="pod-reg-confirm" ref="regConfirmRef" v-model="regForm.confirm" type="password"
                        autocomplete="new-password" maxlength="32" :placeholder="t('auth.confirmPasswordPlaceholder')" />
                    </div>
                  </div>
                  <p class="reg-note" role="status">{{ regMatchHint }}</p>
                </div>
                <p class="reg-form-error" role="alert">{{ regError }}</p>
                <button type="submit" class="pod-primary" :disabled="regBusy">
                  {{ regStep === 1 ? t('identityPod.regNext') : t('identityPod.regCreate') }}
                </button>
                <button type="button" class="pod-inline pod-inline--center reg-back" @click="onRegisterBack">
                  {{ regStep === 1 ? t('identityPod.regBackToLogin') : t('identityPod.regBackToStep1') }}
                </button>
              </form>
            </div>
          </div>
          <div class="scene-footer">
            <span>{{ t('authScene.motto') }}</span>
            <span>LET YOUR IDEAS BEGIN.</span>
          </div>
        </div>
      </div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, reactive, computed, nextTick, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { getLoginChallenge } from '@/api/auth'

// 身份连接舱负责登录与注册的界面编排，凭证由服务端校验。
export interface PodRunResult { ok: boolean; message?: string }
export type LoginPodOutcome = { status: 'entered' | 'retry' | 'closed' }
export type RegisterPodOutcome = { status: 'entered' | 'login' | 'closed'; email?: string }

const props = defineProps<{
  /** 注册弹窗携带的邀请上下文（?token= 分享链接时展示横幅） */
  invite?: import('@/api/auth').InviteLookup | null
}>()

const { t } = useI18n()

// ── 弹窗开关与场景状态 ────────────────────────────────────────────────────
const sceneOpen = ref(false)
const registerOpen = ref(false)
const mode = ref<'login' | 'register'>('login')
const sceneState = ref<'checking' | 'challenge' | 'success' | 'error'>('checking')
const stepIndex = ref(0)
const percent = ref(0)
const failedStep = ref(-1)
const avatarKind = ref<'user' | 'check' | 'bang'>('user')
const eyebrow = ref('')
const sceneTitle = ref('')
const visualLabel = ref('')
const visualSubtitle = ref('')
const displayDescription = ref('')

const sceneTitleRef = ref<HTMLElement>()
const registerTitleRef = ref<HTMLElement>()

// 令牌：关闭弹窗后使仍在排队的定时器/异步续段失效，避免旧流程污染新会话。
let runToken = 0
let activeToken = 0
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- 两条流程的 resolve 值类型不同，由各自 runLogin/openRegister 收窄
let flowResolve: ((value: any) => void) | null = null

const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
let typeTimer: ReturnType<typeof setInterval> | undefined

function wait(ms: number): Promise<boolean> {
  return new Promise(resolve => setTimeout(() => resolve(activeToken === runToken && activeToken !== 0), ms))
}

function stale(): boolean {
  return activeToken !== runToken
}

function lockBody(lock: boolean) {
  if (lock) document.body.style.overflow = 'hidden'
  else document.body.style.overflow = ''
}

watch([sceneOpen, registerOpen], ([a, b]) => lockBody(a || b))

onBeforeUnmount(() => {
  runToken++
  if (typeTimer) clearInterval(typeTimer)
  lockBody(false)
})

function beginFlow(): number {
  const token = ++runToken
  activeToken = token
  return token
}

function finishFlow(result: unknown) {
  const resolve = flowResolve
  flowResolve = null
  runToken++
  authenticate = undefined
  challengeRejected.value = false
  sceneOpen.value = false
  registerOpen.value = false
  resolve?.(result)
}

// 打字机式状态描述，尊重系统的减弱动效偏好。
function setStatus(text: string) {
  if (typeTimer) clearInterval(typeTimer)
  if (reducedMotion.matches || !text) {
    displayDescription.value = text
    return
  }
  displayDescription.value = ''
  let n = 0
  typeTimer = setInterval(() => {
    n++
    displayDescription.value = text.slice(0, n)
    if (n >= text.length && typeTimer) clearInterval(typeTimer)
  }, 22)
}

function progress(step: number, pct: number) {
  stepIndex.value = step
  percent.value = pct
}

const stepItems = computed(() => mode.value === 'register'
  ? [
      { label: t('identityPod.regStepConfirm'), caption: t('identityPod.regStepConfirmCap') },
      { label: t('identityPod.regStepCreate'), caption: t('identityPod.regStepCreateCap') },
      { label: t('identityPod.regStepReady'), caption: t('identityPod.regStepReadyCap') },
    ]
  : [
      { label: t('identityPod.stepAccount'), caption: t('identityPod.stepAccountCap') },
      { label: t('identityPod.stepCredential'), caption: t('identityPod.stepCredentialCap') },
      { label: t('identityPod.stepConnect'), caption: t('identityPod.stepConnectCap') },
    ])

const progressCaption = computed(() =>
  mode.value === 'register' ? t('identityPod.regProgressCaption') : t('identityPod.progressCaption'))

function isStepDone(i: number): boolean {
  return i < stepIndex.value || percent.value === 100
}
function isStepActive(i: number): boolean {
  return i === stepIndex.value && i !== failedStep.value && percent.value < 100
}
function dotText(i: number): string {
  if (i === failedStep.value) return '!'
  if (isStepDone(i)) return '✓'
  return '0' + (i + 1)
}

// ── 终态按钮 ─────────────────────────────────────────────────────────────
const primaryLabel = ref('')
const secondaryLabel = ref('')
const secondaryVisible = ref(false)
const primaryAction = ref<(() => void) | null>(null)
const secondaryAction = ref<(() => void) | null>(null)

// ── 登录验证码 ──────────────────────────────────────────────────────────────
const codeInputs = ref<(HTMLInputElement | null)[]>([])
const codeValues = ref(['', '', '', ''])
const challenge = ref<Awaited<ReturnType<typeof getLoginChallenge>>>()
const codeLoading = ref(false)
const codeBusy = ref(false)
const challengeError = ref('')
const challengeRejected = ref(false)
const filledCount = computed(() => codeValues.value.filter(Boolean).length)
let authenticate: ((id: string, answer: string) => Promise<PodRunResult>) | undefined

function setCodeInput(element: unknown, index: number) {
  codeInputs.value[index] = element as HTMLInputElement | null
}

function selectCodeInput(event: FocusEvent) {
  (event.target as HTMLInputElement).select()
}

function runLogin(options: { run: (id: string, answer: string) => Promise<PodRunResult> }): Promise<LoginPodOutcome> {
  const promise = new Promise<LoginPodOutcome>(resolve => { flowResolve = resolve })
  beginFlow()
  authenticate = options.run
  mode.value = 'login'
  sceneState.value = 'challenge'
  avatarKind.value = 'user'
  eyebrow.value = t('identityPod.sceneTag')
  visualLabel.value = t('identityPod.visualLabelKey')
  visualSubtitle.value = t('identityPod.visualSubtitleLink')
  sceneTitle.value = t('identityPod.challengeTitle')
  setStatus(t('identityPod.challengeDesc'))
  sceneOpen.value = true
  void nextTick(() => sceneTitleRef.value?.focus())
  void loadChallenge()
  return promise
}

async function loadChallenge(error = '') {
  const token = activeToken
  challenge.value = undefined
  codeValues.value = ['', '', '', '']
  challengeError.value = error
  challengeRejected.value = !!error
  codeLoading.value = true
  try {
    const result = await getLoginChallenge()
    if (runToken !== token) return
    if (!result.id || !result.image?.startsWith('data:image/png;base64,')) {
      throw new Error('Invalid verification image')
    }
    challenge.value = result
  } catch {
    if (runToken === token && !challengeRejected.value) challengeError.value = t('auth.loginErrorRetry')
  } finally {
    if (runToken === token) {
      codeLoading.value = false
      void nextTick(() => {
        if (runToken === token && challenge.value) codeInputs.value[0]?.focus()
      })
    }
  }
}

function onCodeInput(index: number, event: Event) {
  if (codeBusy.value) return
  const input = event.target as HTMLInputElement
  const edit = event as InputEvent
  const raw = edit.inputType?.startsWith('delete') ? '' : edit.data ?? input.value
  const characters = raw.replace(/[^a-z0-9]/gi, '').toUpperCase().slice(0, 4 - index)
  if (!characters) {
    input.value = codeValues.value[index] = ''
    return
  }
  if (challengeRejected.value) {
    challengeRejected.value = false
    challengeError.value = ''
  }
  for (const [offset, character] of Array.from(characters).entries()) {
    codeValues.value[index + offset] = character
  }
  input.value = characters[0]
  codeInputs.value[Math.min(index + characters.length, 3)]?.focus()
  void submitCode()
}

function onCodeKeyDown(index: number, event: KeyboardEvent) {
  if (event.key === 'Backspace' && !codeValues.value[index] && index > 0 ||
      event.key === 'ArrowLeft' && index > 0) {
    event.preventDefault()
    codeInputs.value[index - 1]?.focus()
  } else if (event.key === 'ArrowRight' && index < 3) {
    event.preventDefault()
    codeInputs.value[index + 1]?.focus()
  } else if (event.key === 'Enter') {
    event.preventDefault()
    void submitCode()
  }
}

async function submitCode() {
  if (!challenge.value || !authenticate || codeBusy.value || filledCount.value !== 4) return
  const token = activeToken
  codeBusy.value = true
  const result = await authenticate(challenge.value.id, codeValues.value.join('')).catch(() => ({ ok: false }))
  if (runToken !== token) return
  codeBusy.value = false
  if (result.ok) {
    showLoginSuccess()
    void nextTick(() => sceneTitleRef.value?.focus())
    return
  }
  await loadChallenge(t('identityPod.failDesc'))
}

function showLoginSuccess() {
  sceneState.value = 'success'
  progress(3, 100)
  avatarKind.value = 'check'
  eyebrow.value = t('identityPod.successEyebrow')
  sceneTitle.value = t('identityPod.successTitle')
  visualLabel.value = t('identityPod.visualLabelConnected')
  setStatus(t('identityPod.successDesc'))
  primaryLabel.value = t('identityPod.successEnter')
  primaryAction.value = () => finishFlow({ status: 'entered' })
  secondaryVisible.value = true
  secondaryLabel.value = t('identityPod.successBack')
  secondaryAction.value = () => finishFlow({ status: 'retry' })
}

function onSceneEsc() {
  if (mode.value === 'register') { finishFlow({ status: 'closed' }); return }
  if (!codeBusy.value) finishFlow({ status: sceneState.value === 'success' ? 'retry' : 'closed' })
}

// ── 注册两步流程 ─────────────────────────────────────────────────────────
const regStep = ref<1 | 2>(1)
const regForm = reactive({ username: '', email: '', password: '', confirm: '' })
const regError = ref('')
const regBusy = ref(false)
const regUsernameRef = ref<HTMLInputElement>()
const regEmailRef = ref<HTMLInputElement>()
const regPassRef = ref<HTMLInputElement>()
const regConfirmRef = ref<HTMLInputElement>()

const regMatchHint = computed(() => {
  if (!regForm.confirm) return t('identityPod.regMatchPending')
  return regForm.confirm === regForm.password
    ? t('identityPod.regMatchOk')
    : t('identityPod.regMatchBad')
})

function resetRegisterForm() {
  regStep.value = 1
  regForm.username = ''
  regForm.email = ''
  regForm.password = ''
  regForm.confirm = ''
  regError.value = ''
  regBusy.value = false
}

async function openRegister(options: {
  /** 执行真实注册请求；resolve {ok:false} 时回到第二步可修改重试 */
  run: (payload: { username: string; email: string; password: string }) => Promise<PodRunResult>
  /** 注册成功后按钮文案：true=邀请注册已自动登录，进入工作台；false=返回登录 */
  autoLogin: boolean
}): Promise<RegisterPodOutcome> {
  const promise = new Promise<RegisterPodOutcome>(resolve => { flowResolve = resolve })
  const token = beginFlow()
  activeToken = token
  mode.value = 'register'
  registerRun = options.run
  registerAutoLogin = options.autoLogin
  resetRegisterForm()
  registerOpen.value = true
  await nextTick()
  regUsernameRef.value?.focus()
  void token
  return promise
}

function onRegisterBack() {
  if (regBusy.value) return
  if (regStep.value === 2) {
    regStep.value = 1
    regError.value = ''
    nextTick(() => regUsernameRef.value?.focus())
  } else {
    finishFlow({ status: 'closed' })
  }
}

function onRegisterEsc() {
  if (regBusy.value) return
  finishFlow({ status: 'closed' })
}

function validateRegisterStep(step: 1 | 2): string {
  const username = regForm.username.trim()
  const email = regForm.email.trim()
  if (step === 1) {
    if (!username) return t('auth.usernameRequired')
    if (username.length < 2) return t('auth.usernameMinLength')
    if (username.length > 20) return t('auth.usernameMaxLength')
    if (!/^[a-zA-Z0-9_\u4e00-\u9fa5]+$/.test(username)) return t('auth.usernameInvalid')
    if (!email) return t('auth.emailRequired')
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return t('auth.emailInvalid')
    return ''
  }
  const password = regForm.password
  if (!password) return t('auth.passwordRequired')
  if (password.length < 8) return t('auth.passwordMinLength')
  if (password.length > 32) return t('auth.passwordMaxLength')
  if (!/[a-zA-Z]/.test(password)) return t('auth.passwordMustContainLetter')
  if (!/\d/.test(password)) return t('auth.passwordMustContainNumber')
  if (!regForm.confirm) return t('auth.confirmPasswordRequired')
  if (regForm.confirm !== password) return t('auth.passwordMismatch')
  return ''
}

let registerRun: ((payload: { username: string; email: string; password: string }) => Promise<PodRunResult>) | null = null
let registerAutoLogin = false

async function onRegisterSubmit() {
  if (regBusy.value) return
  const error = validateRegisterStep(regStep.value)
  if (error) {
    regError.value = error
    return
  }
  regError.value = ''
  if (regStep.value === 1) {
    regStep.value = 2
    nextTick(() => regPassRef.value?.focus())
    return
  }
  if (!registerRun) return
  // 关闭两步表单，打开身份连接舱播放创建进度。
  regBusy.value = true
  registerOpen.value = false
  mode.value = 'register'
  failedStep.value = -1
  sceneState.value = 'checking'
  avatarKind.value = 'user'
  eyebrow.value = t('identityPod.regCreatingEyebrow')
  visualLabel.value = t('identityPod.visualLabelLink')
  visualSubtitle.value = t('identityPod.visualSubtitleCreate')
  sceneTitle.value = t('identityPod.regCreatingTitle')
  progress(0, 8)
  setStatus(t('identityPod.regDescConfirm'))
  primaryAction.value = null
  secondaryAction.value = null
  secondaryVisible.value = false
  sceneOpen.value = true
  await nextTick()
  sceneTitleRef.value?.focus()

  const runPromise = registerRun({
    username: regForm.username.trim(),
    email: regForm.email.trim(),
    password: regForm.password,
  }).catch((err: unknown) => ({
    ok: false as const,
    message: err instanceof Error ? err.message : String(err),
  }))
  if (!await wait(1100)) { regBusy.value = false; return }
  progress(1, 46)
  setStatus(t('identityPod.regDescCreate'))
  const result = await runPromise
  await wait(500)
  if (stale()) { regBusy.value = false; return }

  if (!result.ok) {
    showRegisterFailure(result.message)
    regBusy.value = false
    return
  }
  progress(2, 82)
  setStatus(t('identityPod.regDescReady'))
  if (!await wait(900)) { regBusy.value = false; return }
  sceneState.value = 'success'
  progress(3, 100)
  avatarKind.value = 'check'
  eyebrow.value = t('identityPod.regSuccessEyebrow')
  sceneTitle.value = t('identityPod.regSuccessTitle')
  visualLabel.value = t('identityPod.visualLabelBorn')
  setStatus(t('identityPod.regSuccessDesc', { name: regForm.username.trim() }))
  if (registerAutoLogin) {
    primaryLabel.value = t('identityPod.successEnter')
    primaryAction.value = () => finishFlow({ status: 'entered', email: regForm.email.trim() })
  } else {
    primaryLabel.value = t('identityPod.regSuccessLogin')
    primaryAction.value = () => finishFlow({ status: 'login', email: regForm.email.trim() })
  }
  secondaryVisible.value = false
  regBusy.value = false
}

function showRegisterFailure(message?: string) {
  sceneState.value = 'error'
  failedStep.value = 1
  avatarKind.value = 'bang'
  eyebrow.value = t('identityPod.failEyebrow')
  sceneTitle.value = t('identityPod.regFailTitle')
  visualLabel.value = t('identityPod.visualLabelTryAgain')
  setStatus(message?.trim() ? message : t('auth.registerFailed'))
  primaryLabel.value = t('identityPod.regFailBack')
  primaryAction.value = () => {
    // 回到两步表单第二步，保留已填信息便于修改重试。
    sceneOpen.value = false
    regStep.value = 2
    regError.value = message?.trim() || t('auth.registerFailed')
    registerOpen.value = true
    nextTick(() => regPassRef.value?.focus())
  }
  secondaryVisible.value = false
}

defineExpose({
  runLogin,
  openRegister,
})
</script>

<style scoped lang="less" src="./identity-pod.less"></style>
