import { test, expect } from '@playwright/test'
import { spawn } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { createServer } from 'node:net'
import { randomUUID } from 'node:crypto'
import { once } from 'node:events'

let origin, book, csrf
const pending = page => page.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith('reader:pending:')).length)
const scroll = (page, ratio) => page.locator('.reading-scroll').evaluate((el, n) => { el.scrollTop = (el.scrollHeight - el.clientHeight) * n }, ratio)
const position = page => page.locator('.reading-scroll').evaluate(el => el.scrollTop / (el.scrollHeight - el.clientHeight))
const go = (page, route) => page.evaluate(hash => { location.hash = hash }, route)
const progress = async page => (await (await page.request.get(`${origin}/api/v1/books/${book.id}/progress`)).json()).data

test.beforeEach(async ({ page }, info) => {
  const dir = await mkdtemp(join(process.env.PI_SCRATCH_DIR || tmpdir(), 'reader-test-'))
  const socket = createServer().listen(0, '127.0.0.1')
  await once(socket, 'listening')
  const addr = `127.0.0.1:${socket.address().port}`
  origin = `http://${addr}`
  await new Promise(resolve => socket.close(resolve))
  const setupToken = randomUUID()
  const binary = process.env.READER_BINARY || resolve('../dist', process.platform === 'win32' ? 'reader.exe' : 'reader')
  const server = spawn(binary, ['serve'], { cwd: dir, env: {
    ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.toUpperCase().startsWith('READER_'))),
    READER_HTTP_ADDR: addr, READER_DATA_DIR: dir, READER_DB_DRIVER: 'sqlite', READER_COOKIE_SECURE: 'false', READER_SETUP_TOKEN: setupToken,
  } })
  info.cleanup = async () => {
    if (server.pid && server.exitCode === null && server.signalCode === null) {
      const exit = once(server, 'exit')
      server.kill()
      await exit
    }
    await rm(dir, { recursive: true, force: true, maxRetries: 4 })
  }
  await once(server, 'spawn')
  await expect.poll(() => fetch(origin + '/health/ready').then(r => r.ok).catch(() => false)).toBe(true)
  const user = { username: 'e2euser', password: randomUUID() }
  const post = async (path, options) => {
    const response = await page.request.post(origin + '/api/v1/' + path, { headers: { Origin: origin, 'X-CSRF-Token': csrf || '' }, ...options })
    expect(response.ok(), await response.text()).toBeTruthy()
    return (await response.json()).data
  }
  await post('setup', { data: { ...user, setupToken } })
  await post('auth/login', { data: user })
  csrf = (await page.context().cookies()).find(c => c.name === 'reader_csrf').value
  const text = [1, 2, 3].map(n => `第${n}章 测试章节\n` + Array.from({ length: 100 }, (_, i) => `第${i}段，清晨的阳光照在山间的小路上，旅人继续向前走。`).join('\n')).join('\n')
  book = await post('imports', { multipart: { file: { name: 'sample.txt', mimeType: 'text/plain', buffer: Buffer.from(text) } } })
  expect(book.chapterCount).toBe(3)
})
test.afterEach(async ({}, info) => { await info.cleanup?.() })

test('primary tabs keep content visible on cold and cached switches', async ({ page }) => {
  await page.route('**/assets/*View-*.js', async route => {
    await new Promise(resolve => setTimeout(resolve, 310))
    await route.continue()
  })
  await page.route('**/api/v1/rankings/meta', async route => {
    await new Promise(resolve => setTimeout(resolve, 160))
    await route.fulfill({ json: { data: { platforms: [] } } })
  })
  await page.goto(origin)
  await expect(page.locator('.shelf-cover')).toBeVisible()
  await page.evaluate(() => {
    const flashes = new Set()
    let id
    function sample() {
      const main = document.querySelector('main')
      const blocks = [...(main?.children || [])].filter(el => el.offsetHeight && el.getBoundingClientRect().top < innerHeight)
      if (!blocks.length || main.innerText.includes('页面加载中') || blocks.some(el => Number(getComputedStyle(el).opacity) < 0.15)) {
        flashes.add(location.hash)
      }
      id = requestAnimationFrame(sample)
    }
    sample()
    window.stopSampling = () => { cancelAnimationFrame(id); return [...flashes] }
  })
  for (const colorScheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme })
    for (const [tab, title] of [['ranking', '排行榜'], ['search', '搜索'], ['profile', '我的'], ['library', '我的书架']]) {
      await page.locator(`.bottom-nav a[href="#/${tab}"]`).tap()
      await expect(page.locator('main h1')).toContainText(title)
      if (tab === 'ranking') await expect(page.locator('.ranking-loading')).toHaveCount(0)
      await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    }
  }
  expect(await page.evaluate(() => window.stopSampling())).toEqual([])
})

test('returning tabs paint at their saved offsets and slow details keep the shelf title', async ({ page }) => {
  let reads = 0
  await page.route('**/api/v1/books', route => {
    reads++
    return route.fulfill({ json: { data: Array.from({ length: 12 }, (_, i) => ({ ...book, id: i ? `test-${i}` : book.id })) } })
  })
  await page.route('**/api/v1/rankings/meta', route => route.fulfill({ json: { data: {
    platforms: [{ id: 'one', name: '平台', boards: [{ id: 'a', name: '热门' }] }]
  } } }))
  await page.route('**/api/v1/rankings?*', route => route.fulfill({ json: { data: {
    items: Array.from({ length: 20 }, (_, i) => ({ rank: i + 1, title: `书名${i}` }))
  } } }))
  await page.goto(origin)
  const tab = name => page.locator(`.bottom-nav a[href="#/${name}"]`).tap()
  await expect(page.locator('.shelf-cover')).toHaveCount(12)
  await page.evaluate(() => scrollTo(0, 420))
  await tab('ranking')
  await expect(page.locator('.ranking-card')).toHaveCount(20)
  await page.evaluate(() => {
    scrollTo(0, 860)
    window.jumps = []
    function sample() {
      if (document.querySelector('.ranking-card') && scrollY !== 860) window.jumps.push(['ranking', scrollY])
      if (document.querySelector('.shelf-cover') && scrollY !== 420) window.jumps.push(['library', scrollY])
      window.frame = requestAnimationFrame(sample)
    }
    sample()
  })
  for (const name of ['library', 'ranking', 'library']) {
    await tab(name)
    await expect(page.locator(name === 'library' ? '.shelf-cover' : '.ranking-card').first()).toBeVisible()
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  }
  expect(await page.evaluate(() => { cancelAnimationFrame(window.frame); return window.jumps })).toEqual([])
  expect(reads).toBe(1)
  let release
  const gate = new Promise(resolve => { release = resolve })
  await page.route(`**/api/v1/books/${book.id}`, async route => { await gate; await route.continue() })
  try {
    await page.locator('.shelf-item h3 a').first().tap()
    await expect(page.locator('.book-detail h1')).toHaveText(book.title)
    await expect(page.locator('.detail-actions-primary a')).toBeVisible()
  } finally { release() }
})

test('shelf menu dots have a contrasting backing in both themes', async ({ page }) => {
  await page.goto(origin)
  const menu = page.locator('.shelf-menu .icon-button')
  for (const colorScheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme })
    await expect(page.locator('html')).toHaveAttribute('data-appearance', colorScheme)
    await page.getByLabel('网格视图').click()
    await expect(menu).toHaveCSS('background-image', /radial-gradient\(circle, rgba\(17, 27, 36, 0.8\)/)
    await expect(menu.locator('svg')).toHaveCSS('stroke', 'rgb(255, 255, 255)')
    await menu.tap()
    await expect(page.locator('.shelf-options')).toBeVisible()
    await menu.tap()
    await page.getByLabel('列表视图').click()
    await expect(menu).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    await expect(menu.locator('svg')).toHaveCSS('stroke', await page.locator('body').evaluate(el => getComputedStyle(el).color))
  }
})

test('mobile shelf, admin entry and retained search without redundant TOC requests', async ({ page }) => {
  let toc = 0
  page.on('request', req => { if (req.url().endsWith('/chapters')) toc++ })
  await page.goto(origin)
  await expect(page.locator('.shelf-cover')).toBeVisible()
  await expect(page.locator('.bottom-nav a')).toHaveCount(4)
  expect(await page.locator('.bottom-nav a').evaluateAll(links => links.every(a => a.getBoundingClientRect().right <= innerWidth))).toBe(true)
  await page.locator('.bottom-nav [href="#/profile"]').click()
  await expect(page.locator('.profile-links [href="#/admin"]')).toBeVisible()
  await go(page, '/search')
  const input = page.locator('.search-input-box input')
  await input.fill('山间')
  await page.route('**/api/v1/books', route => route.abort())
  await go(page, '/library')
  await expect(page.locator('.shelf-cover')).toBeVisible()
  await go(page, '/search')
  await expect(input).toHaveValue('山间')
  expect(toc).toBe(0)
})

test('cached text opens offline, reconnect syncs and cloud conflict restores same chapter', async ({ page, context }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'connection', { value: { effectiveType: '4g', type: 'wifi' } }))
  await page.goto(`${origin}/#/read/${book.id}`)
  await expect(page.locator('.reading-paper')).toContainText('第99段')
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  await expect.poll(() => page.evaluate(async () => {
    const request = indexedDB.open('reader_offline_v1:' + localStorage.getItem('reader:offline-owner'))
    return new Promise(resolve => { request.onsuccess = () => {
      const count = request.result.transaction('chapter_contents').objectStore('chapter_contents').count()
      count.onsuccess = () => resolve(count.result)
    } })
  })).toBe(3)
  await go(page, '/library')
  await expect(page.locator('.continue-progress-val')).toContainText('全书约')
  await context.setOffline(true)
  await page.locator('.shelf-cover').click()
  await expect(page.locator('.reading-paper')).toContainText('第99段')
  await page.waitForFunction(() => document.querySelector('.reading-scroll')?.scrollHeight > 2000)
  await page.waitForTimeout(150)
  await scroll(page, 0.44)
  await expect.poll(() => pending(page)).toBe(1)
  const journal = await page.evaluate(() => JSON.parse(localStorage.getItem(Object.keys(localStorage).find(k => k.startsWith('reader:pending:')))))
  expect(journal.position).toBeCloseTo(0.44, 2)
  const ack = page.waitForResponse(r => r.url().endsWith('/progress') && r.request().method() === 'PUT' && r.ok(), { timeout: 5000 })
  await context.setOffline(false)
  expect((await (await ack).json()).data.position).toBeCloseTo(0.44, 2)
  await expect.poll(() => pending(page)).toBe(0)
  const saved = await progress(page)
  expect(saved.position).toBeCloseTo(0.44, 2)
  await page.setViewportSize({ width: 812, height: 375 })
  await expect.poll(() => position(page)).toBeCloseTo(0.44, 1)
  const response = await page.request.put(`${origin}/api/v1/books/${book.id}/progress`, { headers: { Origin: origin, 'X-CSRF-Token': csrf }, data: { ...saved, position: 0.76 } })
  expect(response.ok()).toBeTruthy()
  await scroll(page, 0.6)
  await page.getByText('使用云端位置', { exact: true }).click({ timeout: 6000 })
  await expect.poll(() => position(page)).toBeCloseTo(0.76, 2)
  expect(await pending(page)).toBe(0)
})

test('cache cleanup preserves offline journal and shelf reconnect uploads it', async ({ page, context }) => {
  await page.goto(origin)
  await page.locator('.shelf-cover').click()
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  await context.setOffline(true)
  await scroll(page, 0.32)
  await expect.poll(() => pending(page)).toBe(1)
  await go(page, '/library?cache=1')
  await page.getByText('清理全部', { exact: true }).click({ timeout: 5000 })
  const cancel = page.locator('.confirm-btn-cancel')
  await expect(cancel).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await expect(page.locator('.confirm-actions button').last()).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(cancel).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(page.getByText('清理全部', { exact: true })).toBeFocused()
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '清理', exact: true }).click()
  await expect(page.getByText(/已清理 1 本/)).toBeVisible()
  expect(await pending(page)).toBe(1)
  await context.setOffline(false)
  await expect.poll(() => pending(page)).toBe(0)
  expect((await progress(page)).position).toBeCloseTo(0.32, 2)
})

test('offline write failure is visible when browser storage is unavailable', async ({ page, context }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, 'indexedDB', { value: undefined })
    Storage.prototype.setItem = () => { throw new DOMException('quota', 'QuotaExceededError') }
  })
  await page.goto(`${origin}/#/read/${book.id}`)
  await expect(page.getByText(/本机缓存写入失败/)).toBeVisible()
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  await context.setOffline(true)
  await scroll(page, 0.2)
  await expect(page.getByText(/云端与本机保存均失败/)).toBeVisible()
  expect(await pending(page)).toBe(0)
})

test('late chapter response cannot replace newer selection; font and slide changes keep text in view', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'connection', { value: { saveData: true } }))
  const list = (await (await page.request.get(`${origin}/api/v1/books/${book.id}/chapters`)).json()).data
  await page.goto(`${origin}/#/read/${book.id}`)
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  const slow = `**/chapters/${list[1].id}`
  await page.route(slow, async route => {
    await new Promise(resolve => setTimeout(resolve, 700))
    await route.continue()
  })
  const started = page.waitForRequest(slow)
  await go(page, `/read/${book.id}/${list[1].id}`)
  await started
  await expect(page.locator('.reading-paper h1')).toContainText('第1章', { timeout: 400 })
  await go(page, `/read/${book.id}/${list[2].id}`)
  await expect.poll(async () => (await progress(page)).chapterIndex).toBe(2)
  await expect(page.locator('.reading-paper h1')).toContainText('第3章')
  await scroll(page, 0.5)
  await expect.poll(async () => (await progress(page)).position).toBeCloseTo(0.5, 2)
  const first = await page.locator('.chapter-paragraph').evaluateAll(nodes => nodes.findIndex(p => p.getBoundingClientRect().bottom > 10))
  const marker = page.locator('.chapter-paragraph').nth(first)
  await expect(marker).toBeInViewport()
  await expect(page.locator('.reader-micro-status')).toBeVisible()
  await page.keyboard.press('Escape')
  const settings = page.locator('[aria-label="阅读偏好设置"]').first()
  await expect(settings).toBeVisible()
  await settings.focus()
  await expect(settings).toBeFocused()
  await page.keyboard.press('Space')
  await expect(page.locator('.reader-drawer')).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(page.locator('.reader-drawer :focus')).toHaveCount(1)
  await page.locator('.setting-stepper').first().getByText('+', { exact: true }).click()
  await expect(marker).toBeInViewport()
  await page.locator('.mode-tab-btn').first().click()
  await expect(page.locator('.reading-scroll.mode-slide')).toBeVisible()
  await expect(marker).toBeInViewport()
})

test('offline first read and offline restart use only cached resources', async ({page, context}) => {
  await page.goto(`${origin}/#/book/${book.id}`)
  await page.getByRole('button', {name:'离线全书'}).click()
  await expect(page.locator('.offline-cached-count')).toContainText('已缓存 3 / 3 章')
  await go(page, '/library')
  await expect(page.locator('.shelf-cover')).toBeVisible()
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)
  expect(await page.evaluate(async () => {
    const keys = await caches.keys()
    return (await (await caches.open(keys.find(k => k.startsWith('reader-shell-')))).keys()).some(r => r.url.includes('/api/'))
  })).toBe(false)
  await context.setOffline(true)
  await page.locator('.shelf-cover').click()
  await expect(page.locator('.reading-paper')).toContainText('第99段')
  const cold = await context.newPage()
  await cold.goto(origin)
  await expect(cold.getByText(/离线模式 ·/)).toBeVisible()
  await cold.locator('.shelf-cover').click()
  await expect(cold.locator('.reading-paper')).toContainText('第99段')
  await page.close()
  await scroll(cold, 0.36)
  await expect.poll(() => pending(cold)).toBe(1)
  await context.setOffline(false)
  await expect.poll(() => pending(cold)).toBe(0)
  expect((await progress(cold)).position).toBeCloseTo(0.36, 2)
})

test('logout clears offline access and unsupported workers still allow cached reading', async ({page, context}) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'serviceWorker', {value:undefined}))
  await page.goto(`${origin}/#/book/${book.id}`)
  await expect(page.getByText(/离线启动未就绪/)).toBeVisible()
  await page.getByRole('button', {name:'离线全书'}).click()
  await expect(page.locator('.offline-cached-count')).toContainText('已缓存 3 / 3 章')
  await go(page, '/library')
  await expect(page.locator('.shelf-cover')).toBeVisible()
  await context.setOffline(true)
  await page.locator('.shelf-cover').click()
  await expect(page.locator('.reading-paper')).toContainText('第99段')
  await context.setOffline(false)
  await go(page, '/profile')
  await page.locator('.profile-logout').click()
  await expect(page.locator('.auth-layout')).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('reader:offline-owner'))).toBeNull()
  await expect.poll(() => page.evaluate(async () => (await indexedDB.databases()).filter(db => db.name.startsWith('reader_offline_v1:')).length)).toBe(0)
})

test('appearance follows system before Vue, persists override and handles midnight', async ({page}) => {
  await page.emulateMedia({colorScheme:'dark'})
  await page.clock.setFixedTime(new Date(2026, 2, 1, 23, 30))
  await page.addInitScript(() => window.addEventListener('appearance-change', () => {
    window.initialTheme = [document.documentElement.dataset.appearance, !!document.querySelector('#app')]
  }, { once:true }))
  await page.goto(origin)
  expect(await page.evaluate(() => window.initialTheme)).toEqual(['dark',false])
  await page.locator('.appearance-switch').click()
  await page.reload()
  const html = page.locator('html')
  await expect(html).toHaveAttribute('data-appearance','light')
  const toggle = page.getByRole('button', { name: '切换到夜间模式' })
  await expect(toggle.locator('svg')).toBeVisible()
  await expect(toggle).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await page.setViewportSize({ width: 320, height: 568 })
  const [icon, add] = await page.locator('.header-actions > *').evaluateAll(items =>
    items.map(item => ({ width: item.offsetWidth, y: item.offsetTop, x: item.getBoundingClientRect().left })))
  expect(icon.width).toBeGreaterThanOrEqual(44)
  expect(icon.y).toBeCloseTo(add.y, 0)
  expect(add.x + add.width).toBeLessThanOrEqual(320)
  await page.setViewportSize({ width: 375, height: 812 })
  await go(page,'/profile')
  await page.getByRole('button',{name:'定时'}).click()
  await expect(html).toHaveAttribute('data-appearance','dark')
  await page.locator('input[type=time]').first().fill('07:00')
  await expect(html).toHaveAttribute('data-appearance','light')
  await page.getByRole('button',{name:'跟随系统'}).click()
  await expect(html).toHaveAttribute('data-appearance','dark')
})

test('long titles, recent switching, filters and shelf return position', async ({page}) => {
  const list = Array.from({length:26}, (_,i) => ({...book, id:i === 12 ? book.id : `test${i}`,
    title:`${i} 山海与清晨的风`.repeat(6), author:'山间的旅人'.repeat(6),
    progress:i < 2 ? {chapterIndex:i,chapterTitle:'山海之间'.repeat(20),position:.56} : undefined}))
  await page.route('**/api/v1/books', r => r.fulfill({json:{data:list}}))
  await page.goto(origin)
  await expect(page.locator('.shelf-item')).toHaveCount(12)
  await page.getByLabel('下一本').click()
  await expect(page.locator('.resume h2')).toHaveText(list[1].title)
  for (const width of [320,375,768,812,1440,1920]) {
    await page.setViewportSize({width,height:width===812 ? 375 : 812})
    expect(await page.evaluate(() => document.documentElement.scrollWidth),`width ${width}`).toBe(width)
    expect(await page.locator('.resume h2 a').evaluate(el => el.offsetHeight <= parseFloat(getComputedStyle(el).lineHeight)*2+1)).toBe(true)
  }
  await page.setViewportSize({width:375,height:650})
  await page.getByRole('button',{name:'在读',exact:true}).click()
  await expect(page.locator('.shelf-item')).toHaveCount(2)
  await page.getByRole('button',{name:'全部',exact:true}).click()
  await page.getByText('显示设置').click()
  await page.getByLabel('浏览方式').selectOption({label:'分页浏览'})
  await page.getByRole('button',{name:'下一页'}).click()
  const first = page.locator('.shelf-item').first()
  await expect(first).toHaveAttribute('data-book',book.id)
  await expect.poll(async () => (await first.boundingBox()).y).toBeLessThan(40)
  await page.evaluate(() => window.scrollBy(0,140))
  const top = (await first.boundingBox()).y
  await first.locator('h3 a').click()
  await expect(page.locator('.offline-cached-count')).toBeVisible()
  await page.goBack()
  await expect(first).toHaveAttribute('data-book',book.id)
  await expect.poll(async () => (await first.boundingBox()).y).toBeCloseTo(top,0)
})

test('scroll paging waits for the final line but not the chapter footer', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(`${origin}/#/read/${book.id}`)
  const last = page.locator('.chapter-paragraph').last()
  await expect(last).toContainText('第99段')
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  const placeLastLine = gap => last.evaluate((p, gap) => {
    const el = p.closest('.reading-scroll')
    el.scrollTop += p.getBoundingClientRect().bottom - el.getBoundingClientRect().bottom + gap
  }, gap)
  await placeLastLine(-80)
  await page.touchscreen.tap(330, 400)
  await expect(page.locator('.reading-paper h1')).toContainText('第1章')
  await expect(last).toBeInViewport()
  await placeLastLine(80)
  expect(await position(page)).toBeLessThan(1)
  await page.touchscreen.tap(330, 400)
  await expect(page.locator('.reading-paper h1')).toContainText('第2章')
  await expect(page.locator('.chapter-paragraph').first()).toBeInViewport()
})

test('slide rotation keeps the original page and the final column contains text', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(`${origin}/#/read/${book.id}`)
  await expect(page.locator('.reading-paper')).toContainText('第99段')
  await expect.poll(async () => (await progress(page)).version).toBe(1)
  await page.touchscreen.tap(180, 400)
  await page.locator('[aria-label="阅读偏好设置"]:visible').first().click()
  await page.locator('.mode-tab-btn').first().click()
  await page.keyboard.press('Escape')
  const el = page.locator('.reading-scroll.mode-slide')
  await expect(el).toBeVisible()
  const column = () => el.evaluate(node => node.scrollLeft / node.clientWidth)
  for (let i = 1; i <= 3; i++) {
    await page.touchscreen.tap(330, 400)
    await expect.poll(column).toBe(i)
  }
  // Let the post-scroll anchor capture settle before rotating.
  await page.waitForTimeout(200)
  for (let i = 0; i < 2; i++) {
    await page.setViewportSize({ width: 812, height: 375 })
    await expect.poll(() => el.evaluate(node => node.clientWidth)).toBe(812)
    await page.waitForTimeout(200)
    await page.setViewportSize({ width: 375, height: 812 })
    await expect.poll(column).toBe(3)
  }
  await el.evaluate(node => { node.scrollLeft = node.scrollWidth })
  await expect(page.locator('.chapter-paragraph').last()).toBeInViewport()
  await page.touchscreen.tap(330, 400)
  await expect(page.locator('.reading-paper h1')).toContainText('第2章')
  await expect.poll(column).toBe(0)
})
