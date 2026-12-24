import { computed, ref, watchEffect } from 'vue'

function detectLanguage(): 'zh' | 'en' {
  return navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en'
}

const translations = {
  zh: {
    loading: '加载中...',
    auth: {
      title: '登录',
      subtitle: '输入访问密码以查看和安装产品。',
      password: '访问密码',
      signIn: '登录',
      signingIn: '登录中...',
      logout: '退出登录',
      invalidPassword: '密码错误，请重试。',
      rateLimited: '尝试次数过多，请稍后重试。',
      loginFailed: '无法登录，请重试。',
      logoutFailed: '无法退出登录，请重试。'
    },
    catalog: {
      title: '所有产品',
      subtitle: '选择产品以查看可用版本并安装到您的设备。',
      empty: '暂无已发布的产品。'
    },
    error: {
      title: '页面暂时不可用',
      loadFailed: '加载产品信息失败'
    },
    actions: {
      allProducts: '所有产品',
      view: '查看',
      retry: '重试',
      install: '安装',
      installing: '正在安装...',
      download: '下载',
      downloadIPA: '下载 IPA',
      downloadUDIDProfile: '下载 UDID 采集描述文件',
      scan: '扫码安装',
      unavailable: '暂不可用'
    },
    stats: {
      date: '日期',
      version: '版本',
      build: '构建',
      size: '大小',
      download: '下载',
      requires: '要求',
      format: '格式'
    },
    sections: {
      whatsNew: '新内容',
      previousBuilds: '历史构建',
      otherBuilds: '其他构建',
      information: '信息',
      noChangelog: '此构建没有更新说明。'
    },
    info: {
      identifier: '标识',
      platform: '平台',
      architecture: '架构',
      channel: '渠道',
      downloads: '下载次数'
    },
    source: {
      globalDescription: '复制包含全部已发布 iOS 最新版本的 AltStore 兼容源，在 LiveContainer 中添加后即可安装。',
      productDescription: '将此产品的 AltStore 兼容源添加到 LiveContainer，或复制当前 IPA 直链。',
      copyGlobal: '复制全局 LiveContainer 源',
      copyProduct: '复制 LiveContainer 源',
      copyIPA: '复制 IPA 直链',
      copying: '正在获取...',
      copied: '已复制',
      copyFailed: '复制失败，请重试',
      manualCopy: '也可选中下方链接并手动复制。',
      validUntil: '订阅链接有效期至',
      ipaExpiry: '密码模式下的 IPA 直链有效期为一小时。',
      globalURL: '全局 LiveContainer 源地址',
      productURL: '产品 LiveContainer 源地址',
      ipaURL: 'IPA 直链'
    },
    variant: {
      version: '版本',
      safariHint: '请在 Safari 中打开此页面以安装应用。',
      iosFooter: 'Ad Hoc 签名的 iOS 版本仅适用于其描述文件中已授权的设备。'
    },
    time: {
      justNow: '刚刚',
      minutesAgo: '分钟前',
      hoursAgo: '小时前',
      daysAgo: '天前',
      weeksAgo: '周前',
      monthsAgo: '个月前'
    }
  },
  en: {
    loading: 'Loading...',
    auth: {
      title: 'Sign in',
      subtitle: 'Enter the access password to browse and install products.',
      password: 'Access password',
      signIn: 'Sign in',
      signingIn: 'Signing in...',
      logout: 'Sign out',
      invalidPassword: 'Incorrect password. Please try again.',
      rateLimited: 'Too many attempts. Please wait a minute and try again.',
      loginFailed: 'Unable to sign in. Please try again.',
      logoutFailed: 'Unable to sign out. Please try again.'
    },
    catalog: {
      title: 'All products',
      subtitle: 'Choose a product to view available versions and install it on your device.',
      empty: 'No products have been published yet.'
    },
    error: {
      title: 'This page is temporarily unavailable',
      loadFailed: 'Failed to load product information'
    },
    actions: {
      allProducts: 'All products',
      view: 'View',
      retry: 'Try again',
      install: 'Install',
      installing: 'Installing...',
      download: 'Download',
      downloadIPA: 'Download IPA',
      downloadUDIDProfile: 'Download UDID collection profile',
      scan: 'Scan to install',
      unavailable: 'Unavailable'
    },
    stats: {
      date: 'Date',
      version: 'Version',
      build: 'Build',
      size: 'Size',
      download: 'download',
      requires: 'Requires',
      format: 'Format'
    },
    sections: {
      whatsNew: "What's New",
      previousBuilds: 'Previous builds',
      otherBuilds: 'Other builds',
      information: 'Information',
      noChangelog: 'No release notes for this build.'
    },
    info: {
      identifier: 'Identifier',
      platform: 'Platform',
      architecture: 'Architecture',
      channel: 'Channel',
      downloads: 'Downloads'
    },
    source: {
      globalDescription: 'Copy an AltStore-compatible source with the latest published iOS releases, then add it in LiveContainer.',
      productDescription: 'Add this product’s AltStore-compatible source to LiveContainer, or copy the current IPA link.',
      copyGlobal: 'Copy global LiveContainer source',
      copyProduct: 'Copy LiveContainer source',
      copyIPA: 'Copy IPA link',
      copying: 'Preparing...',
      copied: 'Copied',
      copyFailed: 'Couldn’t copy. Try again',
      manualCopy: 'You can also select and copy the link below.',
      validUntil: 'Subscription link valid until',
      ipaExpiry: 'In password mode, IPA links expire after one hour.',
      globalURL: 'Global LiveContainer source URL',
      productURL: 'Product LiveContainer source URL',
      ipaURL: 'IPA direct link'
    },
    variant: {
      version: 'Version',
      safariHint: 'Open this page in Safari to install. Other browsers cannot install apps.',
      iosFooter: 'Ad Hoc iOS builds install only on devices authorized by their provisioning profile.'
    },
    time: {
      justNow: 'Just now',
      minutesAgo: 'min ago',
      hoursAgo: 'h ago',
      daysAgo: 'd ago',
      weeksAgo: 'w ago',
      monthsAgo: 'mo ago'
    }
  }
}

export type Language = 'zh' | 'en'

const currentLanguage = ref<Language>(detectLanguage())

watchEffect(() => {
  document.documentElement.lang = currentLanguage.value
})

export function useI18n() {
  const t = computed(() => translations[currentLanguage.value])

  const setLanguage = (lang: Language) => {
    currentLanguage.value = lang
  }

  const getLanguage = () => currentLanguage.value

  return { t, setLanguage, getLanguage }
}
