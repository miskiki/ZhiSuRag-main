import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import TDesign from 'tdesign-vue-next'
import 'tdesign-vue-next/dist/tdesign.css'
import '../../src/assets/theme/theme.css'
import i18n from '../../src/i18n'
import { installTDesignIconOfflineGuard } from '../../src/utils/tdesign-icon-offline'
import Preview from './Preview.vue'

// Source components navigate only inside this in-memory preview router.
// No production router, login bootstrap, backend, or API proxy is installed.
const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/:pathMatch(.*)*', component: { render: () => null } }],
})
installTDesignIconOfflineGuard()
i18n.global.locale.value = 'zh-CN'
const app = createApp(Preview)
app.use(createPinia()).use(TDesign).use(i18n).use(router)
router.push('/platform/workbench').then(() => app.mount('#app'))
