import assert from 'node:assert/strict'
import test from 'node:test'
import 'vue'
import { readFileSync } from 'node:fs'

const settingsView = readFileSync(new URL('../views/settings/GeneralSettings.vue', import.meta.url), 'utf8')

test('general settings exposes the same three controls for every role and edition', () => {
  const template = settingsView.split('</template>')[0]
  assert.deepEqual([...template.matchAll(/<label>\{\{ \$t\('([^']+)'\) \}\}<\/label>/g)].map((match) => match[1]), [
    'language.language', 'theme.theme', 'font.fontSize',
  ])
  assert.doesNotMatch(template, /v-if|font\.uiFont|font\.monoFont|autoCheckUpdate/)
})

test('default fonts apply despite saved choices while font size follows the active user', async () => {
  const savedDocument = Object.getOwnPropertyDescriptor(globalThis, 'document')
  const savedStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const values = new Map<string, string>([
    ['zhishu_user', JSON.stringify({ id: 'reader' })],
    ['ZhiShu_reader_font_sans', 'times'], ['ZhiShu_reader_font_mono', 'cascadia'],
    ['ZhiShu_reader_font_size', 'large'], ['ZhiShu_admin_font_sans', 'georgia'],
    ['ZhiShu_admin_font_mono', 'monaco'], ['ZhiShu_admin_font_size', 'small'],
  ])
  const css = new Map<string, string>()
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
  } })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: {
    documentElement: { style: { setProperty: (key: string, value: string) => css.set(key, value) } },
  } })
  try {
    const font = await import('./useFont.ts')
    font.initFont()
    assert.equal(css.get('--app-font-family'), font.SANS_STACKS.system)
    assert.equal(css.get('--app-font-family-mono'), font.MONO_STACKS.system)
    assert.equal(css.get('zoom'), '1.125')
    assert.equal(font.useFont().setFontSize('normal'), true)
    assert.equal(values.get('ZhiShu_reader_font_size'), 'normal')
    values.set('zhishu_user', JSON.stringify({ id: 'admin' }))
    font.reloadFontFromStorage()
    assert.equal(css.get('--app-font-family'), font.SANS_STACKS.system)
    assert.equal(css.get('--app-font-family-mono'), font.MONO_STACKS.system)
    assert.equal(css.get('zoom'), '0.875')
    assert.equal('setSansFont' in font.useFont(), false)
    assert.equal('setMonoFont' in font.useFont(), false)
  } finally {
    if (savedDocument) Object.defineProperty(globalThis, 'document', savedDocument)
    else Reflect.deleteProperty(globalThis, 'document')
    if (savedStorage) Object.defineProperty(globalThis, 'localStorage', savedStorage)
    else Reflect.deleteProperty(globalThis, 'localStorage')
  }
})

