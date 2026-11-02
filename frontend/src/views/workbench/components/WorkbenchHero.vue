<template>
  <section class="design-hero" :class="{ 'motion-paused': paused || knowledgeMotionPaused || pageHidden }">
    <div class="design-hero__layout">
    <div class="design-hero__copy">
      <div class="design-hero__eyebrow"><span />连接知识 · 发现价值</div>
      <h2>{{ $t('workbench.hero.title') }}</h2>
      <p>{{ $t('workbench.hero.subtitle') }}</p>
      <div class="design-hero__actions">
        <t-button theme="primary" @click="go('/platform/creatChat')"><template #icon><t-icon name="chat" size="16px" /></template>{{ $t('workbench.hero.explore') }}<t-icon name="arrow-right" size="14px" /></t-button>
        <button class="design-hero__link" @click="go('/platform/knowledge-bases')">{{ $t('workbench.hero.manage') }}<t-icon name="arrow-right" size="14px" /></button>
      </div>
    </div>
    <div class="design-hero__art" aria-hidden="true">
      <svg viewBox="0 0 440 180" fill="none">
        <defs>
          <linearGradient id="vector-plane" x1="90" y1="20" x2="350" y2="170" gradientUnits="userSpaceOnUse"><stop stop-color="#d8eee5" stop-opacity=".6"/><stop offset="1" stop-color="#c8dce9" stop-opacity=".25"/></linearGradient>
          <linearGradient id="vector-route"><stop stop-color="#398c78" stop-opacity="0"/><stop offset=".5" stop-color="#398c78"/><stop offset="1" stop-color="#6e99b6" stop-opacity="0"/></linearGradient>
        </defs>
        <g stroke="#8badb5" stroke-width=".7" stroke-opacity=".4">
          <path d="m85 105 134-67 136 67-136 67Z" fill="url(#vector-plane)"/>
          <path d="m85 88 134-67 136 67-136 67Z" fill="url(#vector-plane)"/>
          <path v-for="n in 7" :key="'a'+n" :d="`M${85+n*17} ${88-n*8.5} l136 67 M${219+n*17} ${21+n*8.5} l-134 67`"/>
        </g>
        <g class="design-vector-scan" stroke="#3c9e83" stroke-width="1.3"><path d="m137 62 136 67"/><path d="m154 53 136 67" stroke-opacity=".22"/></g>
        <g fill="#f7fcfa" stroke="#619e91" stroke-width="1.2">
          <circle cx="169" cy="80" r="4"/><circle cx="219" cy="105" r="4"/><circle cx="270" cy="80" r="4"/><circle cx="219" cy="54" r="4"/>
          <path d="m219 40 64 32-64 32-64-32Z" fill="#d9eee6" fill-opacity=".35"/>
        </g>
        <path class="design-flow" d="M8 120C80 120 80 72 155 72M283 72c76 0 67-42 149-42" stroke="url(#vector-route)" stroke-width="2" stroke-dasharray="20 90"/>
        <g fill="#78a8b6" opacity=".5"><circle v-for="n in 6" :key="n" :cx="335+n*12" cy="145" r="1.5"/></g>
      </svg>
    </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { knowledgeMotionPaused } from '@/components/knowledge-space/motion'

defineProps<{ paused?: boolean }>()
const router = useRouter()
const go = (path: string) => router.push(path)
const pageHidden = ref(document.hidden)
const onVisibility = () => { pageHidden.value = document.hidden }
onMounted(() => document.addEventListener('visibilitychange', onVisibility))
onBeforeUnmount(() => document.removeEventListener('visibilitychange', onVisibility))
</script>

<style scoped>
.design-hero{position:relative;isolation:isolate;container:design-hero/inline-size;min-height:0;padding:22px 28px;margin-bottom:18px;border:1px solid #fffffff0;border-radius:18px;background:linear-gradient(112deg,#fffffff5 0%,#ffffffc9 49%,#edf6f360 76%,#eaf1f573 100%);box-shadow:0 10px 34px #3c64720b,inset 0 1px 0 #fff;overflow:hidden}
.design-hero::before{content:'';position:absolute;inset:0;z-index:-1;background:radial-gradient(ellipse at 77% 35%,#b7d9ce24,transparent 54%)}
.design-hero__layout{display:grid;grid-template-columns:minmax(0,1.25fr) minmax(0,.85fr);gap:22px;align-items:center;width:100%}
.design-hero__copy{position:relative;min-width:0}.design-hero__eyebrow{display:flex;align-items:center;gap:8px;color:#6e8d81;font-size:10px;letter-spacing:1.5px;margin-bottom:8px}.design-hero__eyebrow>span{width:5px;height:5px;border-radius:50%;background:#4d9e7d}
.design-hero h2{margin:0;color:#243d42;font-size:28px;font-weight:500;line-height:1.4;letter-spacing:.1px;text-wrap:balance}.compact-break{display:none}.design-hero p{margin:10px 0 0;color:#657b83;font-size:12px;line-height:1.9}.design-hero__actions{display:flex;flex-wrap:wrap;align-items:center;gap:12px 24px;margin-top:14px}.design-hero__actions .t-button{height:36px;border-radius:8px;font-size:12px;box-shadow:0 3px 10px #168b6314}.design-hero__actions .t-button :deep(.t-button__text){display:flex;align-items:center;gap:8px}.design-hero__link{display:flex;align-items:center;gap:8px;border:0;background:none;font-size:12px;color:#607e7b;padding:7px 0;cursor:pointer}.design-hero__link:hover{color:#168b63}
.design-hero__art{position:relative;display:flex;flex-direction:column;align-items:center;min-width:0;width:100%;pointer-events:none}.design-hero__art svg{display:block;width:100%;height:auto;max-width:440px;height:170px;max-height:170px;aspect-ratio:440/180;overflow:visible}
.design-flow{animation:design-flow 5s linear infinite}.design-vector-scan{animation:design-vector-scan 4s ease-in-out infinite}.motion-paused *{animation-play-state:paused!important}
@keyframes design-flow{to{stroke-dashoffset:-220}}@keyframes design-vector-scan{0%,100%{transform:translate(0,0);opacity:.3}50%{transform:translate(68px,34px);opacity:1}}
@container design-hero (max-width:900px){.design-hero h2{font-size:26px}.design-hero__layout{gap:8px}}
@container design-hero (max-width:600px){.design-hero__layout{grid-template-columns:minmax(0,1fr) 140px}.design-hero h2{font-size:24px}.design-hero__art svg{height:120px;max-width:200px}.design-hero__actions{gap:10px 18px}}
@container design-hero (max-width:440px){.design-hero__layout{grid-template-columns:minmax(0,1fr)}.design-hero__art{display:none}.design-hero h2{font-size:23px}}
@media(prefers-reduced-motion:reduce){.design-hero *{animation:none!important}}
:global(html[theme-mode="dark"]) .design-hero{background:var(--wy-panel);border-color:var(--wy-line)}
:global(html[theme-mode="dark"]) .design-hero h2{color:var(--wy-text)}
:global(html[theme-mode="dark"]) .design-hero p,:global(html[theme-mode="dark"]) .design-hero__link{color:var(--wy-sub)}
:global(html[theme-mode="dark"]) .design-hero__art{opacity:.5}
</style>
