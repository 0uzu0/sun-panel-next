(function () {
  'use strict';

  var SDK = window.sunPanel;
  var STORAGE_KEY = 'daybook.events.v1';
  var COLORS = ['coral', 'sea', 'amber', 'plum', 'sky'];
  var WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
  var SETTING_THEME = { '跟随系统': 'system', '浅色': 'light', '深色': 'dark', system: 'system', light: 'light', dark: 'dark' };
  var SETTING_ACCENT = { '珊瑚': 'coral', '海松': 'sea', '琥珀': 'amber', '紫藤': 'plum', coral: 'coral', sea: 'sea', amber: 'amber', plum: 'plum' };
  var SETTING_VIEW = { '全部': 'all', '即将': 'upcoming', '过往': 'past', all: 'all', upcoming: 'upcoming', past: 'past' };
  var DAY_MS = 86400000;

  var el = {};
  ['app', 'syncStatus', 'syncText', 'addButton', 'loadingView', 'statePanel', 'stateTitle', 'stateText', 'retryButton',
    'workspace', 'spotlight', 'heroKicker', 'heroEdit', 'heroContent', 'heroTitle', 'heroCount', 'heroPrefix', 'heroNumber',
    'heroUnit', 'heroDate', 'heroTag', 'heroNote', 'heroEmpty', 'heroEmptyTitle', 'heroEmptyText', 'heroEmptyAdd',
    'heroFoot', 'progressLabel', 'progressValue', 'progressTrack', 'progressBar', 'collectionTitle', 'filters',
    'eventList', 'collectionEmpty', 'collectionEmptyTitle', 'collectionEmptyText', 'liveAnnounce',
    'editorLayer', 'editor', 'editorEyebrow', 'editorTitle', 'editorDescription', 'closeEditor', 'titleInput', 'titleCount',
    'dateInput', 'colorSwatches', 'noteInput', 'noteCount', 'pinInput', 'editorError', 'deleteButton', 'cancelEditor',
    'saveEvent', 'toastRegion'].forEach(function (id) { el[id] = document.getElementById(id); });

  var events = [];
  var settings = {};
  var currentFilter = 'all';
  var editingId = null;
  var chosenColor = 'coral';
  var heroId = null;
  var lastFocused = null;
  var initSeen = false;
  var pendingDelete = null;
  var saving = false;
  var saveTimer = null;

  function icon(name, cls) {
    var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('class', cls || 'icon');
    svg.setAttribute('aria-hidden', 'true');
    var use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
    use.setAttribute('href', '#i-' + name);
    svg.appendChild(use);
    return svg;
  }

  function announce(message) {
    el.liveAnnounce.textContent = '';
    window.setTimeout(function () { el.liveAnnounce.textContent = message; }, 30);
  }

  function setSync(state, text) {
    el.syncStatus.dataset.state = state;
    el.syncText.textContent = text;
  }

  function showState(title, text, retry) {
    el.loadingView.hidden = true;
    el.workspace.hidden = true;
    el.statePanel.hidden = false;
    el.stateTitle.textContent = title;
    el.stateText.textContent = text;
    el.retryButton.hidden = !retry;
  }

  function showWorkspace() {
    el.statePanel.hidden = true;
    el.loadingView.hidden = true;
    el.workspace.hidden = false;
  }

  function parseDate(value) {
    var match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(value || ''));
    if (!match) return null;
    var date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
    if (date.getFullYear() !== Number(match[1]) || date.getMonth() !== Number(match[2]) - 1 || date.getDate() !== Number(match[3])) return null;
    return date;
  }

  function startOfToday() {
    var now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), now.getDate());
  }

  function dayDiff(dateValue) {
    var target = parseDate(dateValue);
    if (!target) return 0;
    return Math.round((target.getTime() - startOfToday().getTime()) / DAY_MS);
  }

  function formatDate(value) {
    var date = parseDate(value);
    if (!date) return value;
    return date.getFullYear() + '年' + (date.getMonth() + 1) + '月' + date.getDate() + '日 · ' + WEEKDAYS[date.getDay()];
  }

  function uid() {
    if (window.crypto && typeof window.crypto.randomUUID === 'function') return window.crypto.randomUUID();
    return 'd' + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
  }

  function applySettings(values) {
    settings = values || {};
    var theme = SETTING_THEME[settings.theme] || 'system';
    var accent = SETTING_ACCENT[settings.accent] || 'coral';
    var resolvedTheme = theme;
    if (theme === 'system') resolvedTheme = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    document.documentElement.dataset.theme = resolvedTheme;
    document.documentElement.dataset.accent = accent;

    var requestedView = SETTING_VIEW[settings['default-view']];
    if (requestedView && (currentFilter === 'all' || !requestedView)) {
      if (!initSeen) currentFilter = requestedView;
    }
  }

  function normalize(raw) {
    if (!Array.isArray(raw)) return [];
    return raw.filter(function (item) {
      return item && typeof item === 'object' && typeof item.title === 'string' && parseDate(item.date);
    }).map(function (item) {
      return {
        id: typeof item.id === 'string' ? item.id : uid(),
        title: item.title.slice(0, 40),
        date: item.date,
        note: typeof item.note === 'string' ? item.note.slice(0, 120) : '',
        color: COLORS.indexOf(item.color) >= 0 ? item.color : 'coral',
        pinned: !!item.pinned,
        createdAt: typeof item.createdAt === 'string' ? item.createdAt : new Date().toISOString()
      };
    });
  }

  function sortedEvents() {
    return events.slice().sort(function (a, b) {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
      var ad = dayDiff(a.date);
      var bd = dayDiff(b.date);
      var aUp = ad >= 0, bUp = bd >= 0;
      if (aUp !== bUp) return aUp ? -1 : 1;
      if (aUp) return ad - bd;
      return bd - ad;
    });
  }

  function pickHero(list) {
    var pinned = list.filter(function (item) { return item.pinned; });
    var pool = pinned.length ? pinned : list;
    var upcoming = pool.filter(function (item) { return dayDiff(item.date) >= 0; });
    if (upcoming.length) return upcoming.reduce(function (best, item) { return dayDiff(item.date) < dayDiff(best.date) ? item : best; });
    if (!pool.length) return null;
    return pool.reduce(function (best, item) { return dayDiff(item.date) > dayDiff(best.date) ? item : best; });
  }

  function renderHero() {
    var hero = events.filter(function (item) { return item.id === heroId; })[0] || null;
    if (!hero) hero = pickHero(sortedEvents());
    heroId = hero ? hero.id : null;
    el.heroEdit.hidden = !hero;
    el.heroFoot.hidden = !hero;
    el.heroContent.hidden = !hero;
    el.heroEmpty.hidden = !!hero;

    if (!hero) {
      el.heroKicker.textContent = '下一件值得期待的事';
      el.heroEmptyTitle.textContent = '把期待，写进日历';
      el.heroEmptyText.textContent = '记下一个重要的日子，让平凡的生活多一点盼头。';
      return;
    }

    var diff = dayDiff(hero.date);
    el.heroKicker.textContent = hero.pinned ? '置顶的日子' : (diff >= 0 ? '下一件值得期待的事' : '值得回望的日子');
    el.heroTitle.textContent = hero.title;
    el.heroPrefix.textContent = diff > 0 ? '还有' : (diff < 0 ? '已经' : '就在');
    el.heroNumber.textContent = diff === 0 ? '今天' : String(Math.abs(diff));
    el.heroUnit.textContent = diff === 0 ? '' : '天';
    el.heroCount.setAttribute('aria-label', diff > 0 ? ('还有 ' + diff + ' 天') : (diff < 0 ? ('已经过去 ' + Math.abs(diff) + ' 天') : '就是今天'));
    el.heroDate.textContent = formatDate(hero.date);
    el.heroTag.hidden = !hero.pinned;
    el.heroTag.textContent = '置顶';
    el.heroNote.textContent = hero.note || '';
    el.heroNote.hidden = !hero.note;

    var percent;
    if (diff < 0) {
      percent = 100;
      el.progressLabel.textContent = '这段日子';
      el.progressValue.textContent = '已珍藏';
    } else {
      var created = new Date(hero.createdAt);
      var total = (parseDate(hero.date).getTime() - created.getTime()) / DAY_MS;
      var elapsed = (startOfToday().getTime() - created.getTime()) / DAY_MS;
      percent = total > 0 ? Math.max(0, Math.min(100, Math.round(elapsed / total * 100))) : 100;
      el.progressLabel.textContent = '等待进度';
      el.progressValue.textContent = percent < 2 ? '刚刚启程' : percent < 50 ? '慢慢靠近' : percent < 100 ? '越来越近' : '就是今天';
    }
    el.progressBar.style.width = percent + '%';
    el.progressTrack.setAttribute('aria-valuenow', String(percent));
  }

  function renderList() {
    var list = sortedEvents();
    var counts = {
      all: list.length,
      upcoming: list.filter(function (item) { return dayDiff(item.date) >= 0; }).length,
      past: list.filter(function (item) { return dayDiff(item.date) < 0; }).length
    };
    Array.prototype.forEach.call(el.filters.querySelectorAll('.filter-btn'), function (button) {
      var key = button.dataset.filter;
      button.setAttribute('aria-selected', key === currentFilter ? 'true' : 'false');
      button.tabIndex = key === currentFilter ? 0 : -1;
    });
    el.filters.querySelector('[data-count="all"]').textContent = counts.all;
    el.filters.querySelector('[data-count="upcoming"]').textContent = counts.upcoming;
    el.filters.querySelector('[data-count="past"]').textContent = counts.past;

    var visible = list.filter(function (item) {
      if (currentFilter === 'upcoming') return dayDiff(item.date) >= 0;
      if (currentFilter === 'past') return dayDiff(item.date) < 0;
      return true;
    });

    el.eventList.textContent = '';
    el.collectionEmpty.hidden = visible.length > 0;
    if (!visible.length) {
      el.collectionEmptyTitle.textContent = counts.all ? '这里还没有日子' : '还没有日子';
      el.collectionEmptyText.textContent = counts.all ? '换一个分类看看，或记下新的期待。' : '点右上角，把第一个值得记住的日子放进来。';
      return;
    }

    visible.forEach(function (item) {
      var diff = dayDiff(item.date);
      var date = parseDate(item.date);
      var button = document.createElement('button');
      button.type = 'button';
      button.className = 'event-card' + (item.id === heroId ? ' is-hero' : '') + (diff < 0 ? ' is-past' : '');
      button.dataset.color = item.color;
      button.setAttribute('role', 'listitem');
      button.setAttribute('aria-label', item.title + '，' + (diff > 0 ? '还有 ' + diff + ' 天' : diff < 0 ? '已过去 ' + Math.abs(diff) + ' 天' : '就是今天') + '，点击编辑');

      var dateBox = document.createElement('span');
      dateBox.className = 'event-date';
      var day = document.createElement('span');
      day.className = 'date-day';
      day.textContent = String(date.getDate()).padStart(2, '0');
      var mon = document.createElement('span');
      mon.className = 'date-mon';
      mon.textContent = (date.getMonth() + 1) + '月';
      dateBox.appendChild(day);
      dateBox.appendChild(mon);

      var info = document.createElement('span');
      info.className = 'event-info';
      var title = document.createElement('span');
      title.className = 'event-title';
      title.textContent = item.title;
      if (item.pinned) {
        var pin = document.createElement('span');
        pin.className = 'pin-mark';
        pin.textContent = '◆';
        pin.setAttribute('aria-label', '已置顶');
        title.appendChild(pin);
      }
      var sub = document.createElement('span');
      sub.className = 'event-sub';
      sub.textContent = item.note || formatDate(item.date);
      info.appendChild(title);
      info.appendChild(sub);

      var days = document.createElement('span');
      days.className = 'event-days';
      var number = document.createElement('strong');
      number.textContent = diff === 0 ? '今天' : String(Math.abs(diff));
      var unit = document.createElement('small');
      unit.textContent = diff > 0 ? '天后' : diff < 0 ? '天前' : '就是今天';
      days.appendChild(number);
      days.appendChild(unit);

      button.appendChild(dateBox);
      button.appendChild(info);
      button.appendChild(days);
      button.addEventListener('click', function () { openEditor(item.id); });
      el.eventList.appendChild(button);
    });
  }

  function render() {
    renderHero();
    renderList();
  }

  function save() {
    setSync('saving', '正在保存');
    if (!SDK) {
      setSync('error', '未能保存');
      return Promise.resolve(false);
    }
    return SDK.storage.set(STORAGE_KEY, events).then(function () {
      setSync('saved', '已保存');
      return true;
    }).catch(function (error) {
      setSync('error', '保存失败');
      announce('保存失败：' + (error && error.message ? error.message : '未知错误'));
      return false;
    });
  }

  function scheduleSave() {
    if (saveTimer) window.clearTimeout(saveTimer);
    saveTimer = window.setTimeout(function () { saveTimer = null; save(); }, 350);
  }

  function toast(message, actionLabel, action) {
    var node = document.createElement('div');
    node.className = 'toast';
    var text = document.createElement('span');
    text.textContent = message;
    node.appendChild(text);
    if (actionLabel) {
      var button = document.createElement('button');
      button.type = 'button';
      button.textContent = actionLabel;
      button.addEventListener('click', function () {
        action();
        dismiss();
      });
      node.appendChild(button);
    }
    function dismiss() {
      if (!node.parentNode) return;
      node.classList.add('leaving');
      window.setTimeout(function () { if (node.parentNode) node.parentNode.removeChild(node); }, 240);
    }
    el.toastRegion.appendChild(node);
    window.setTimeout(dismiss, actionLabel ? 7000 : 3200);
    return dismiss;
  }

  function showError(message) {
    setSync('error', '出错了');
    showState('暂时打不开日子', message || '请稍后重新打开。', true);
  }

  function setEditorError(message) {
    el.editorError.textContent = message || '';
    el.editorError.hidden = !message;
  }

  function selectSwatch(color) {
    chosenColor = COLORS.indexOf(color) >= 0 ? color : 'coral';
    Array.prototype.forEach.call(el.colorSwatches.querySelectorAll('.swatch'), function (button) {
      button.setAttribute('aria-checked', button.dataset.color === chosenColor ? 'true' : 'false');
    });
  }

  function resetEditor() {
    var today = new Date();
    var localToday = [today.getFullYear(), String(today.getMonth() + 1).padStart(2, '0'), String(today.getDate()).padStart(2, '0')].join('-');
    el.editorEyebrow.textContent = 'NEW MOMENT';
    el.editorTitle.textContent = '记下一个日子';
    el.editorDescription.textContent = '一个名字，一个日期，就足以让那天变得特别。';
    el.titleInput.value = '';
    el.dateInput.value = localToday;
    el.noteInput.value = '';
    el.pinInput.checked = false;
    el.deleteButton.hidden = true;
    el.saveEvent.querySelector('span').textContent = '收进日子';
    selectSwatch('coral');
    updateCounts();
    setEditorError('');
  }

  function openEditor(id) {
    var item = id ? events.filter(function (entry) { return entry.id === id; })[0] : null;
    editingId = item ? item.id : null;
    resetEditor();
    if (item) {
      el.editorEyebrow.textContent = 'EDIT MOMENT';
      el.editorTitle.textContent = '编辑这个日子';
      el.editorDescription.textContent = '改一改名字、日期，或者写一句新的话。';
      el.titleInput.value = item.title;
      el.dateInput.value = item.date;
      el.noteInput.value = item.note;
      el.pinInput.checked = item.pinned;
      el.deleteButton.hidden = false;
      el.saveEvent.querySelector('span').textContent = '保存修改';
      selectSwatch(item.color);
      updateCounts();
    }
    lastFocused = document.activeElement;
    el.editorLayer.hidden = false;
    window.setTimeout(function () { el.titleInput.focus(); }, 20);
  }

  function closeEditor() {
    if (el.editorLayer.hidden) return;
    if (pendingDelete) {
      pendingDelete.restore();
      pendingDelete = null;
    }
    el.editorLayer.hidden = true;
    editingId = null;
    if (lastFocused && typeof lastFocused.focus === 'function') lastFocused.focus();
  }

  function updateCounts() {
    el.titleCount.textContent = el.titleInput.value.length + ' / 40';
    el.noteCount.textContent = el.noteInput.value.length + ' / 120';
  }

  function deleteEvent(id) {
    var index = events.findIndex(function (item) { return item.id === id; });
    if (index < 0) return;
    var removed = events.splice(index, 1)[0];
    var wasHero = heroId === id;
    if (wasHero) heroId = null;
    render();
    scheduleSave();
    closeEditor();
    var timer = null;
    var dismissToast = toast('已删除「' + removed.title + '」', '撤销', function () {
      if (timer) window.clearTimeout(timer);
      events.splice(Math.min(index, events.length), 0, removed);
      if (wasHero) heroId = removed.id;
      render();
      scheduleSave();
    });
    timer = window.setTimeout(function () {
      pendingDelete = null;
    }, 7000);
    pendingDelete = {
      restore: function () {
        if (timer) window.clearTimeout(timer);
        events.splice(Math.min(index, events.length), 0, removed);
        if (wasHero) heroId = removed.id;
        render();
        scheduleSave();
      }
    };
    void dismissToast;
  }

  function submitEditor() {
    var title = el.titleInput.value.trim();
    var date = el.dateInput.value;
    if (!title) {
      setEditorError('给这个日子起个名字吧。');
      el.titleInput.focus();
      return;
    }
    if (!parseDate(date)) {
      setEditorError('请选择一个有效的日期。');
      el.dateInput.focus();
      return;
    }
    var existing = editingId ? events.filter(function (item) { return item.id === editingId; })[0] : null;
    var savedId;
    if (existing) {
      savedId = existing.id;
      existing.title = title;
      existing.date = date;
      existing.note = el.noteInput.value.trim();
      existing.color = chosenColor;
      existing.pinned = el.pinInput.checked;
      announce('已保存修改：' + title);
    } else {
      savedId = uid();
      events.push({
        id: savedId, title: title, date: date,
        note: el.noteInput.value.trim(), color: chosenColor,
        pinned: el.pinInput.checked, createdAt: new Date().toISOString()
      });
      announce('已记下：' + title);
    }
    if (el.pinInput.checked) heroId = savedId;
    render();
    scheduleSave();
    closeEditor();
  }

  function bindEvents() {
    el.addButton.addEventListener('click', function () { openEditor(null); });
    el.heroEmptyAdd.addEventListener('click', function () { openEditor(null); });
    el.heroEdit.addEventListener('click', function () { if (heroId) openEditor(heroId); });
    el.retryButton.addEventListener('click', function () { window.location.reload(); });

    Array.prototype.forEach.call(el.filters.querySelectorAll('.filter-btn'), function (button) {
      button.addEventListener('click', function () {
        currentFilter = button.dataset.filter;
        renderList();
      });
      button.addEventListener('keydown', function (event) {
        if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return;
        event.preventDefault();
        var buttons = Array.prototype.slice.call(el.filters.querySelectorAll('.filter-btn'));
        var index = buttons.indexOf(button);
        var next = buttons[(index + (event.key === 'ArrowRight' ? 1 : buttons.length - 1)) % buttons.length];
        next.click();
        next.focus();
      });
    });

    el.closeEditor.addEventListener('click', closeEditor);
    el.cancelEditor.addEventListener('click', closeEditor);
    el.editorLayer.querySelector('[data-close-modal]').addEventListener('click', closeEditor);
    el.saveEvent.addEventListener('click', submitEditor);
    el.deleteButton.addEventListener('click', function () {
      if (editingId) deleteEvent(editingId);
    });
    el.titleInput.addEventListener('input', updateCounts);
    el.noteInput.addEventListener('input', updateCounts);
    el.titleInput.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') { event.preventDefault(); submitEditor(); }
    });
    Array.prototype.forEach.call(el.colorSwatches.querySelectorAll('.swatch'), function (button) {
      button.addEventListener('click', function () { selectSwatch(button.dataset.color); });
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && !el.editorLayer.hidden) closeEditor();
    });

    if (window.matchMedia) {
      var media = window.matchMedia('(prefers-color-scheme: dark)');
      var listener = function () {
        if ((SETTING_THEME[settings.theme] || 'system') === 'system') applySettings(settings);
      };
      if (media.addEventListener) media.addEventListener('change', listener);
      else if (media.addListener) media.addListener(listener);
    }

    window.addEventListener('message', function (event) {
      var data = event.data;
      if (!data || data.source !== 'sun-panel-host' || data.type !== 'init') return;
      if (!initSeen) { initSeen = true; return; }
      if (SDK) {
        SDK.settings.get().then(applySettings).catch(function () {});
      }
    });

    window.setInterval(function () {
      if (!el.workspace.hidden) render();
    }, 60000);
    document.addEventListener('visibilitychange', function () {
      if (!document.hidden && !el.workspace.hidden) render();
    });
  }

  async function initialize() {
    if (!SDK) {
      showState('还没有连上宿主', '这个页面需要通过 Sun-Panel Next 的微应用入口打开。', true);
      return;
    }
    var loadedSettings = {};
    try { loadedSettings = await SDK.settings.get(); } catch (error) { loadedSettings = {}; }
    applySettings(loadedSettings);
    var stored;
    try { stored = await SDK.storage.get(STORAGE_KEY); } catch (error) { stored = undefined; }
    events = normalize(stored);
    heroId = null;
    showWorkspace();
    render();
    el.addButton.disabled = false;
    setSync('saved', stored ? '已同步' : '准备就绪');
  }

  bindEvents();
  if (SDK) {
    SDK.onReady(function () { initialize().catch(function (error) { showError(error && error.message); }); });
  } else {
    showState('还没有连上宿主', '这个页面需要通过 Sun-Panel Next 的微应用入口打开。', true);
  }
})();
