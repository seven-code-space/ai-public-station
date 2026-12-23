(() => {
  const root = document.documentElement
  const search = document.querySelector('#search')
  const cards = [...document.querySelectorAll('.provider-card')]
  const filters = document.querySelector('#filters')
  const result = document.querySelector('#resultCount')
  const directoryLayout = document.querySelector('.directory-layout')
  const layoutButtons = [...document.querySelectorAll('[data-layout-choice]')]
  const storageKey = 'favorites'
  const translations = {
    zh: {
      heroTitle: '免费 AI 中转站合集',
      updated: '更新于', all: '全部', free: '免费公益', paid: '付费', favoritesOnly: '仅看收藏',
      directory: '站点目录', compareEyebrow: '一览', compareTitle: '额度对比表', faqEyebrow: '常见问题',
      faqTitle: '常见问题', guideEyebrow: '如何选择', guideNav: '选站指南', guideTitle: '选站指南', popularModels: '热门模型',
      provider: '站点', type: '类型', quota: '额度 / 签到', entry: '入口', visitEntry: '注册 / 访问入口', welcome: '新用户福利',
      promoDetails: '推广人奖励与推广码 · 展开查看', copy: '复制', copied: '已复制',
      favoritesTitle: '收藏', themeTitle: '切换主题', searchPlaceholder: '搜索站点、模型、福利或推广码',
      favorite: '收藏站点', gridView: '网格视图', listView: '列表视图', backToTop: '返回顶部',
      count: (shown, total) => shown + ' / ' + total + ' 站'
    },
    en: {
      heroTitle: 'Free AI Relay Directory',
      updated: 'Updated', all: 'All', free: 'Community', paid: 'Paid', favoritesOnly: 'Favorites',
      directory: 'Directory', compareEyebrow: 'AT A GLANCE', compareTitle: 'Quota comparison', faqEyebrow: 'QUESTIONS',
      faqTitle: 'FAQ', guideEyebrow: 'HOW TO CHOOSE', guideNav: 'Guide', guideTitle: 'How to choose', popularModels: 'Popular models',
      provider: 'Provider', type: 'Type', quota: 'Quota / check-in', entry: 'Entry', visitEntry: 'Visit provider', welcome: 'Welcome benefit',
      promoDetails: 'Referral benefits and code · Expand', copy: 'Copy', copied: 'Copied',
      favoritesTitle: 'Favorites', themeTitle: 'Toggle theme', searchPlaceholder: 'Search providers, models, benefits or promo codes',
      favorite: 'Save provider', gridView: 'Grid view', listView: 'List view', backToTop: 'Back to top',
      count: (shown, total) => shown + ' / ' + total + ' providers'
    }
  }

  const knownSlugs = new Set(cards.map(card => card.dataset.slug))
  let favoriteSlugs = []
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || '[]')
    if (Array.isArray(saved)) favoriteSlugs = [...new Set(saved.filter(slug => typeof slug === 'string' && knownSlugs.has(slug)))]
  } catch {
    favoriteSlugs = []
  }

  const backToTop = document.querySelector('#backToTop')
  const topbar = document.querySelector('.topbar')
  const stickyBar = document.querySelector('#stickyBar')

  const syncStickyHeights = () => {
    if (topbar) root.style.setProperty('--topbar-h', topbar.offsetHeight + 'px')
    if (stickyBar) root.style.setProperty('--stickybar-h', stickyBar.offsetHeight + 'px')
  }
  syncStickyHeights()
  if (typeof ResizeObserver === 'function') {
    const observer = new ResizeObserver(syncStickyHeights)
    if (topbar) observer.observe(topbar)
    if (stickyBar) observer.observe(stickyBar)
  } else {
    window.addEventListener('resize', syncStickyHeights)
  }

  if (backToTop) {
    const toggleBackToTop = () => {
      const show = window.scrollY > 360
      backToTop.hidden = !show
      backToTop.classList.toggle('visible', show)
    }
    toggleBackToTop()
    window.addEventListener('scroll', toggleBackToTop, { passive: true })
    backToTop.addEventListener('click', () => {
      window.scrollTo({ top: 0, behavior: 'smooth' })
    })
  }

  const setLanguage = language => {
    const selectedLanguage = language === 'en' ? 'en' : 'zh'
    const labels = translations[selectedLanguage]
    root.dataset.lang = selectedLanguage
    root.lang = selectedLanguage === 'en' ? 'en' : 'zh-CN'
    document.querySelectorAll('[data-i18n]').forEach(element => {
      const value = labels[element.dataset.i18n]
      if (typeof value === 'string') element.textContent = value
    })
    search.placeholder = labels.searchPlaceholder
    document.querySelector('#langButton').textContent = selectedLanguage === 'en' ? 'ZH' : 'EN'
    document.querySelector('#favoritesButton').title = labels.favoritesTitle
    document.querySelector('#themeButton').title = labels.themeTitle
    if (backToTop) {
      backToTop.title = labels.backToTop
      backToTop.setAttribute('aria-label', labels.backToTop)
    }
    document.querySelectorAll('.favorite').forEach(button => { button.setAttribute('aria-label', labels.favorite) })
    layoutButtons.forEach(button => { button.title = labels[button.dataset.layoutChoice === 'grid' ? 'gridView' : 'listView'] })
    document.querySelectorAll('[data-copy]').forEach(button => { button.textContent = labels.copy })
    localStorage.setItem('lang', selectedLanguage)
    updateResults()
  }

  const setFavoriteCount = () => {
    document.querySelector('#favoriteCount').textContent = favoriteSlugs.length
    document.querySelector('#favoriteFilterCount').textContent = favoriteSlugs.length
  }

  const updateFavorites = () => {
    cards.forEach(card => {
      const isFavorite = favoriteSlugs.includes(card.dataset.slug)
      const button = card.querySelector('.favorite')
      button.classList.toggle('active', isFavorite)
      button.setAttribute('aria-pressed', String(isFavorite))
      button.querySelector('[aria-hidden="true"]').textContent = isFavorite ? '★' : '☆'
    })
  }

  const updateResults = () => {
    const query = search.value.toLowerCase().trim()
    const activeFilter = filters.querySelector('.active').dataset.filter
    let visible = 0
    cards.forEach(card => {
      const cardCategories = (card.dataset.categories || card.dataset.category || '').split(',').filter(Boolean)
      const matchesText = !query || card.dataset.search.toLowerCase().includes(query)
      const matchesFilter = activeFilter === 'all' || cardCategories.includes(activeFilter) ||
        (activeFilter === 'favorite' && favoriteSlugs.includes(card.dataset.slug))
      const showCard = matchesText && matchesFilter
      card.classList.toggle('hidden', !showCard)
      if (showCard) visible++
    })
    result.textContent = translations[root.dataset.lang].count(visible, cards.length)
  }

  cards.forEach(card => {
    card.querySelector('.favorite').addEventListener('click', () => {
      const index = favoriteSlugs.indexOf(card.dataset.slug)
      if (index >= 0) favoriteSlugs.splice(index, 1)
      else favoriteSlugs.push(card.dataset.slug)
      localStorage.setItem(storageKey, JSON.stringify(favoriteSlugs))
      setFavoriteCount()
      updateFavorites()
      updateResults()
    })
  })

  filters.addEventListener('click', event => {
    const button = event.target.closest('button[data-filter]')
    if (!button || !filters.contains(button)) return
    filters.querySelectorAll('button').forEach(item => {
      const active = item === button
      item.classList.toggle('active', active)
      item.setAttribute('aria-pressed', String(active))
    })
    updateResults()
  })

  document.querySelector('#favoritesButton').addEventListener('click', () => {
    filters.querySelector('[data-filter="favorite"]').click()
    document.querySelector('#directory').scrollIntoView({ behavior: 'smooth' })
  })

  document.querySelectorAll('.model-chip').forEach(button => {
    button.addEventListener('click', () => {
      search.value = button.dataset.model
      updateResults()
      search.focus()
    })
  })
  search.addEventListener('input', updateResults)
  document.addEventListener('keydown', event => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault()
      search.focus()
    }
    if (event.key === 'Escape') {
      search.value = ''
      updateResults()
    }
  })

  const setLayout = layout => {
    const selectedLayout = layout === 'list' ? 'list' : 'grid'
    directoryLayout.dataset.layout = selectedLayout
    layoutButtons.forEach(button => {
      const active = button.dataset.layoutChoice === selectedLayout
      button.classList.toggle('active', active)
      button.setAttribute('aria-pressed', String(active))
    })
    localStorage.setItem('layout', selectedLayout)
  }
  layoutButtons.forEach(button => {
    button.addEventListener('click', () => setLayout(button.dataset.layoutChoice))
  })

  document.querySelector('#themeButton').addEventListener('click', () => {
    root.dataset.theme = root.dataset.theme === 'light' ? 'dark' : 'light'
    localStorage.setItem('theme', root.dataset.theme)
  })
  document.querySelector('#langButton').addEventListener('click', () => {
    setLanguage(root.dataset.lang === 'en' ? 'zh' : 'en')
  })
  document.querySelectorAll('[data-copy]').forEach(button => {
    button.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(button.dataset.copy)
        button.textContent = translations[root.dataset.lang].copied
      } catch {
        button.textContent = button.dataset.copy
      }
      setTimeout(() => { button.textContent = translations[root.dataset.lang].copy }, 1200)
    })
  })

  setFavoriteCount()
  updateFavorites()
  setLayout(localStorage.getItem('layout') || directoryLayout.dataset.layout)
  setLanguage(localStorage.getItem('lang') || root.dataset.lang)
})()
