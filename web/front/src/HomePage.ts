import { onMounted, ref } from 'vue'
import { useI18n } from './i18n'
import { platformLabel } from './platform'
import { defaultTint, icons } from './chrome'
import { copyText } from './clipboard'

interface CatalogProduct {
  id: string
  name: string
  description: string
  icon_url: string
  platforms: string[]
  url: string
}

export default {
  setup() {
    const { t } = useI18n()
    const loading = ref(true)
    const error = ref('')
    const products = ref<CatalogProduct[]>([])
    const authEnabled = ref(false)
    const needsLogin = ref(false)
    const password = ref('')
    const submitting = ref(false)
    const loginError = ref('')
    const copyingSource = ref(false)
    const sourceCopyState = ref('')
    const sourceCopyValue = ref('')
    const sourceExpiresAt = ref('')

    async function copyGlobalSource() {
      if (copyingSource.value) return
      copyingSource.value = true
      sourceCopyState.value = ''
      sourceCopyValue.value = ''
      sourceExpiresAt.value = ''
      try {
        let sourceURL = `${location.origin}/source.json`
        if (authEnabled.value) {
          const response = await fetch('/api/client/subscription', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: '{}'
          })
          const payload = await response.json()
          if (response.status === 401) {
            needsLogin.value = true
            products.value = []
            return
          }
          if (!response.ok || !payload.ok) throw new Error('subscription unavailable')
          sourceURL = payload.data.source_url
          sourceExpiresAt.value = payload.data.expires_at
        }
        sourceCopyState.value = await copyText(sourceURL) ? 'copied' : 'failed'
        if (sourceCopyState.value === 'failed') sourceCopyValue.value = sourceURL
      } catch {
        sourceCopyState.value = 'failed'
      } finally {
        copyingSource.value = false
      }
    }

    function sourceCopyLabel() {
      if (copyingSource.value) return t.value.source.copying
      if (sourceCopyState.value === 'copied') return t.value.source.copied
      if (sourceCopyState.value === 'failed') return t.value.source.copyFailed
      return t.value.source.copyGlobal
    }

    function formatExpiry(value: string) {
      return new Date(value).toLocaleDateString()
    }

    async function openCatalog() {
      const query = new URLSearchParams(location.search)
      const product = query.get('product')
      const app = query.get('app') || ''
      if (product || app) {
        const path = product ? `/products/${encodeURIComponent(product)}` : `/apps/${encodeURIComponent(app)}`
        const destination = new URL(path, location.origin)
        for (const key of ['platform_id', 'r']) {
          const value = query.get(key)
          if (value) destination.searchParams.set(key, value)
        }
        location.replace(destination.href)
        return
      }
      await loadProducts()
    }

    async function initialize() {
      loading.value = true
      error.value = ''
      try {
        const response = await fetch('/api/client/session')
        const payload = await response.json()
        if (!response.ok || !payload.ok) throw new Error('session unavailable')
        authEnabled.value = payload.data.enabled === true
        needsLogin.value = authEnabled.value && !payload.data.authenticated
        if (!needsLogin.value) await openCatalog()
      } catch {
        error.value = t.value.error.loadFailed
      } finally {
        loading.value = false
      }
    }

    async function loadProducts() {
      loading.value = true
      error.value = ''
      try {
        const response = await fetch('/api/products')
        if (response.status === 401) {
          products.value = []
          authEnabled.value = true
          needsLogin.value = true
          return
        }
        const payload = await response.json()
        if (!response.ok || !payload.ok) throw new Error(t.value.error.loadFailed)
        products.value = payload.data.products
      } catch {
        error.value = t.value.error.loadFailed
      } finally {
        loading.value = false
      }
    }

    async function login() {
      if (submitting.value) return
      submitting.value = true
      loginError.value = ''
      try {
        const response = await fetch('/api/client/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ password: password.value })
        })
        const payload = await response.json()
        if (!response.ok || !payload.ok) {
          loginError.value = response.status === 401 ? t.value.auth.invalidPassword
            : response.status === 429 ? t.value.auth.rateLimited : t.value.auth.loginFailed
          return
        }
        password.value = ''
        needsLogin.value = false
        await openCatalog()
      } catch {
        loginError.value = t.value.auth.loginFailed
      } finally {
        submitting.value = false
      }
    }

    async function logout() {
      if (submitting.value) return
      submitting.value = true
      try {
        const response = await fetch('/api/client/logout', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: '{}'
        })
        if (!response.ok) throw new Error('logout failed')
        products.value = []
        needsLogin.value = true
        password.value = ''
        loginError.value = ''
        error.value = ''
      } catch {
        error.value = t.value.auth.logoutFailed
      } finally {
        submitting.value = false
      }
    }

    onMounted(initialize)
    function platformList(platforms: string[]) {
      return platforms.map(platformLabel).join(' · ')
    }

    return { t, loading, error, products, platformList, initialize, icons, defaultTint,
      authEnabled, needsLogin, password, submitting, loginError, login, logout,
      copyingSource, sourceCopyState, sourceCopyValue, sourceExpiresAt, copyGlobalSource, sourceCopyLabel, formatExpiry }
  },
  template: /* html */ `
    <div class="sf-page">
      <header class="sf-header">
        <div class="sf-header-inner">
          <span class="sf-header-spacer" aria-hidden="true"></span>
          <a href="/catalog" class="sf-wordmark" aria-label="Fenfa"><span>fen</span><span>fa</span></a>
          <button v-if="authEnabled && !needsLogin && !loading" type="button" class="sf-round-button" :disabled="submitting" :aria-label="t.auth.logout" :title="t.auth.logout" @click="logout" v-html="icons.signOut"></button>
          <span v-else class="sf-header-spacer" aria-hidden="true"></span>
        </div>
      </header>

      <main class="sf-main">
        <section class="sf-hero sf-hero-catalog">
          <div class="sf-hero-tint" aria-hidden="true" :style="{ background: defaultTint }"></div>
          <div v-if="needsLogin" class="sf-lock-icon" v-html="icons.lock"></div>
          <h1 class="sf-page-title">{{ needsLogin ? t.auth.title : t.catalog.title }}</h1>
          <p class="sf-page-subtitle">{{ needsLogin ? t.auth.subtitle : t.catalog.subtitle }}</p>
        </section>

        <div v-if="loading" class="sf-state" role="status">
          <div class="sf-spinner"></div>
          <p>{{ t.loading }}</p>
        </div>
        <div v-else-if="error" class="sf-state" role="alert">
          <p>{{ error }}</p>
          <button type="button" class="sf-glass-button sf-glass-button-compact" @click="initialize">{{ t.actions.retry }}</button>
        </div>
        <form v-else-if="needsLogin" class="sf-login" @submit.prevent="login">
          <label for="client-password">{{ t.auth.password }}</label>
          <input id="client-password" v-model="password" type="password" name="password" autocomplete="current-password" required :disabled="submitting" :aria-invalid="!!loginError" :aria-describedby="loginError ? 'client-login-error' : undefined" />
          <p v-if="loginError" id="client-login-error" role="alert" class="sf-login-error">{{ loginError }}</p>
          <button type="submit" class="sf-glass-button" :disabled="submitting || !password">{{ submitting ? t.auth.signingIn : t.auth.signIn }}</button>
        </form>
        <p v-else-if="products.length === 0" class="sf-state">{{ t.catalog.empty }}</p>
        <ul v-else class="sf-catalog" :aria-label="t.catalog.title">
          <li v-for="product in products" :key="product.id">
            <a :href="product.url" class="sf-catalog-row">
              <img v-if="product.icon_url" :src="product.icon_url" alt="" class="sf-catalog-icon" width="60" height="60" />
              <span v-else class="sf-catalog-icon sf-app-icon-fallback" aria-hidden="true">{{ product.name.slice(0, 1).toUpperCase() }}</span>
              <span class="sf-catalog-text">
                <span class="sf-catalog-name">{{ product.name }}</span>
                <span v-if="product.description" class="sf-catalog-description">{{ product.description }}</span>
                <span class="sf-catalog-platforms">{{ platformList(product.platforms) }}</span>
              </span>
              <span class="sf-pill-button" aria-hidden="true">{{ t.actions.view }}</span>
            </a>
          </li>
        </ul>
        <section v-if="!needsLogin" class="sf-section sf-source-section">
          <h2>LiveContainer</h2>
          <p class="sf-source-description">{{ t.source.globalDescription }}</p>
          <button type="button" class="sf-glass-button sf-glass-button-compact sf-source-button" :disabled="copyingSource" @click="copyGlobalSource">{{ sourceCopyLabel() }}</button>
          <p v-if="sourceExpiresAt" class="sf-hint">{{ t.source.validUntil }} {{ formatExpiry(sourceExpiresAt) }}</p>
          <p v-if="sourceCopyState === 'failed'" class="sf-copy-error" role="alert">{{ t.source.manualCopy }}</p>
          <input v-if="sourceCopyValue" class="sf-copy-value" :value="sourceCopyValue" readonly :aria-label="t.source.globalURL" @focus="$event.target.select()" />
        </section>
      </main>
    </div>`
}
