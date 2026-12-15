(function () {
  'use strict'
  var panel = window.sunPanel
  var statusEl = document.getElementById('status')
  var valueEl = document.getElementById('value')
  var settingsEl = document.getElementById('settings')
  var count = 0
  var settings = {}
  var sawInit = false

  function showError(error) {
    statusEl.textContent = '加载失败：' + (error && error.message ? error.message : '未知错误')
  }

  function render() {
    valueEl.textContent = String(count)
    settingsEl.textContent = '步长：' + (settings.step || '1')
  }

  async function refreshSettings() {
    settings = await panel.settings.get()
    render()
  }

  async function initialize() {
    settings = await panel.settings.get()
    var saved = await panel.storage.get('count')
    count = typeof saved === 'number' ? saved : Number(settings.start || 0)
    if (!Number.isFinite(count)) count = 0
    statusEl.textContent = ''
    render()
  }

  if (!panel) {
    statusEl.textContent = '未找到 Sun-Panel 微应用 SDK'
    return
  }

  panel.onReady(function () {
    initialize().catch(showError)
  })

  // 管理界面保存设置后宿主会再次发送 init，此时刷新设置值。
  window.addEventListener('message', function (event) {
    var data = event.data
    if (!data || data.source !== 'sun-panel-host' || data.type !== 'init') return
    if (sawInit) {
      refreshSettings().catch(showError)
    } else {
      sawInit = true
    }
  })

  async function change(delta) {
    count += delta * Number(settings.step || 1)
    render()
    try {
      await panel.storage.set('count', count)
    } catch (error) {
      showError(error)
    }
  }

  document.getElementById('inc').addEventListener('click', function () {
    change(1)
  })
  document.getElementById('dec').addEventListener('click', function () {
    change(-1)
  })
  render()
})()
