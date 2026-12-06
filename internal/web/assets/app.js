const $ = (id) => document.getElementById(id);

const STEP_NAMES = ['选题', '设定', '大纲', '写章', '发布'];
const COMPLETED = {
  draft: 0, topic: 0, topic_selected: 1, setting: 0, setting_done: 1,
  outline: 1, outline_done: 2, writing: 3, writing_done: 3,
  ready: 3, publishing: 4, published: 4
};

let currentId = null;
let busy = false;
let hasKey = false;

function el(tag, cls, text) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text !== undefined) node.textContent = text;
  return node;
}

function renderMeta(target, parts) {
  target.replaceChildren();
  parts.forEach((part, i) => {
    target.appendChild(el('span', 'meta-part', i === 0 ? part : `· ${part}`));
  });
}

async function api(url, options) {
  const res = await fetch(url, options);
  let body = {};
  try { body = await res.json(); } catch (e) { /* empty body */ }
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

function post(url, data) {
  return api(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data)
  });
}

function setJobStatus(kind, text) {
  const box = $('job-status');
  box.className = 'job-status' + (kind ? ' ' + kind : '');
  box.textContent = text || '';
}

const ACTION_BUTTONS = ['btn-setting', 'btn-outline', 'btn-write'];

function syncActionButtons() {
  ACTION_BUTTONS.forEach((id) => { $(id).disabled = busy || !hasKey; });
}

function setBusy(value) {
  busy = value;
  syncActionButtons();
}

function showToast(text) {
  const box = $('toast');
  box.textContent = text;
  box.classList.remove('hidden');
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => box.classList.add('hidden'), 3000);
}

function applyConfigGate() {
  $('config-banner').classList.toggle('hidden', hasKey);
  $('cfg-api-key').placeholder = hasKey ? '已保存，留空不修改' : '请输入 API Key';
  syncActionButtons();
}

function syncProvider() {
  const url = $('cfg-base-url').value.trim().replace(/\/+$/, '');
  const sel = $('cfg-provider');
  let match = '';
  Array.from(sel.options).forEach((opt) => {
    if (opt.value && opt.value.replace(/\/+$/, '') === url) match = opt.value;
  });
  sel.value = match;
}

function resetModelSelect() {
  const sel = $('cfg-model-select');
  sel.replaceChildren();
  const placeholder = document.createElement('option');
  placeholder.value = '';
  placeholder.textContent = '选择模型…';
  sel.appendChild(placeholder);
  sel.classList.add('hidden');
}

async function loadConfig() {
  const cfg = await api('/api/config');
  $('cfg-base-url').value = cfg.base_url || '';
  $('cfg-model').value = cfg.model || '';
  syncProvider();
  resetModelSelect();
  hasKey = !!cfg.has_key;
  applyConfigGate();
  return cfg;
}

async function openSettings() {
  const msg = $('cfg-msg');
  msg.className = 'msg';
  msg.textContent = '';
  try {
    await loadConfig();
  } catch (e) {
    msg.textContent = e.message;
  }
  $('cfg-api-key').value = '';
  $('config-banner').classList.add('hidden');
  $('settings-modal').classList.remove('hidden');
  $('cfg-base-url').focus();
}

function closeSettings() {
  $('settings-modal').classList.add('hidden');
  applyConfigGate();
}

function renderBooks(books) {
  const list = $('book-list');
  list.replaceChildren();
  $('book-count').textContent = `(${books.length})`;
  books.forEach((b) => {
    const item = el('li', 'book-item' + (b.id === currentId ? ' active' : ''));
    item.appendChild(el('div', 't', b.title));
    renderMeta(item.appendChild(el('div', 's')), [b.genre || '未分类', b.current_step, `${b.word_count} 字`]);
    item.addEventListener('click', () => selectBook(b.id));
    list.appendChild(item);
  });
}

async function loadBooks() {
  const books = await api('/api/books');
  renderBooks(books);
  return books;
}

function renderSteps(step) {
  const box = $('steps');
  box.replaceChildren();
  const done = COMPLETED[step] || 0;
  STEP_NAMES.forEach((name, i) => {
    const cls = i < done ? 'done' : (i === done ? 'active' : '');
    const item = el('li', 'step ' + cls);
    item.appendChild(el('span', 'node', String(i + 1)));
    item.appendChild(el('span', 'label', name));
    if (i === 4) {
      const badge = el('span', 'badge', '待实现');
      badge.title = '发布功能待实现';
      item.appendChild(badge);
    }
    box.appendChild(item);
  });
}

function renderOutlines(items) {
  const list = $('outlines');
  list.replaceChildren();
  $('outline-count').textContent = `(${items.length})`;
  if (!items.length) {
    list.appendChild(el('li', 'outline-item sum', '暂无大纲'));
    return;
  }
  items.forEach((o) => {
    const item = el('li', 'outline-item');
    item.appendChild(el('span', 'vol', `卷${o.volume}·${o.seq}`));
    item.appendChild(el('span', '', o.title || '（无标题）'));
    item.appendChild(el('div', 'sum', o.summary || ''));
    list.appendChild(item);
  });
}

function renderChapters(items) {
  const list = $('chapters');
  list.replaceChildren();
  $('chapter-count').textContent = `(${items.length})`;
  if (!items.length) {
    list.appendChild(el('li', 'outline-item sum', '暂无章节'));
    return;
  }
  items.forEach((c) => {
    const item = el('li', 'chapter-item');
    const row = el('button', 'chapter-row');
    row.type = 'button';
    row.appendChild(el('span', 'seq', `第 ${c.seq} 章`));
    row.appendChild(el('span', 'ct', c.title || '（无标题）'));
    row.appendChild(el('span', 'wc', `${c.word_count} 字`));
    const body = el('pre', 'chapter-body hidden');
    row.addEventListener('click', () => toggleChapter(item, body, c.seq));
    item.appendChild(row);
    item.appendChild(body);
    list.appendChild(item);
  });
}

async function toggleChapter(item, body, seq) {
  if (!body.classList.contains('hidden')) {
    body.classList.add('hidden');
    return;
  }
  body.classList.remove('hidden');
  body.textContent = '加载中…';
  try {
    const c = await api(`/api/books/${currentId}/chapters/${seq}`);
    body.textContent = c.content || '（暂无正文）';
  } catch (e) {
    body.textContent = e.message;
  }
}

function renderDetail(d) {
  $('book-title').textContent = d.book.title;
  renderMeta($('book-meta'), [d.book.genre || '未分类', `当前步骤：${d.book.current_step}`, `状态：${d.book.status}`, `${d.book.chapter_count} 章`, `${d.book.word_count} 字`]);
  renderSteps(d.book.current_step);
  $('setting').textContent = d.setting || '暂无设定';
  renderOutlines(d.outlines);
  renderChapters(d.chapters);
  $('empty').classList.add('hidden');
  $('detail').classList.remove('hidden');
}

async function selectBook(id) {
  currentId = id;
  renderBooks(await api('/api/books'));
  const d = await api(`/api/books/${id}`);
  if (currentId !== id) return;
  renderDetail(d);
  setJobStatus('', '');
}

function pollJob(id) {
  return new Promise((resolve, reject) => {
    const started = Date.now();
    const tick = async () => {
      try {
        const j = await api('/api/jobs/' + encodeURIComponent(id));
        if (j.state === 'running') {
          setJobStatus('running', '任务执行中，请稍候…');
          if (Date.now() - started > 10 * 60 * 1000) {
            reject(new Error('任务超时'));
            return;
          }
          setTimeout(tick, 500);
          return;
        }
        if (j.state === 'error') {
          setJobStatus('error', j.message || '任务失败');
          reject(new Error(j.message || '任务失败'));
          return;
        }
        setJobStatus('done', '完成');
        resolve(j);
      } catch (e) {
        reject(e);
      }
    };
    tick();
  });
}

async function runJob(url, data) {
  if (busy || currentId === null) return;
  setBusy(true);
  setJobStatus('running', '任务已提交…');
  try {
    const out = await post(url, data);
    await pollJob(out.job_id);
  } catch (e) {
    setJobStatus('error', e.message);
  } finally {
    setBusy(false);
    try {
      await loadBooks();
      if (currentId !== null) await selectBook(currentId);
    } catch (e) {
      setJobStatus('error', e.message);
    }
  }
}

$('new-book-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const msg = $('new-msg');
  msg.className = 'msg';
  try {
    const out = await post('/api/books', {
      title: $('new-title').value.trim(),
      genre: $('new-genre').value.trim()
    });
    msg.className = 'msg ok';
    msg.textContent = '已创建';
    $('new-title').value = '';
    $('new-genre').value = '';
    await loadBooks();
    await selectBook(out.id);
  } catch (err) {
    msg.textContent = err.message;
  }
});

$('btn-setting').addEventListener('click', () => runJob(`/api/books/${currentId}/setting`, {}));
$('btn-outline').addEventListener('click', () => runJob(`/api/books/${currentId}/outline`, {
  volumes: Number($('volumes').value),
  chapters: Number($('chapters-per-volume').value)
}));
$('btn-write').addEventListener('click', () => runJob(`/api/books/${currentId}/write`, {
  chapters: Number($('write-chapters').value)
}));

$('btn-settings').addEventListener('click', openSettings);
$('btn-cancel-config').addEventListener('click', closeSettings);
$('settings-modal').addEventListener('click', (e) => {
  if (e.target === $('settings-modal')) closeSettings();
});

$('cfg-provider').addEventListener('change', (e) => {
  $('cfg-base-url').value = e.target.value;
  resetModelSelect();
});

$('cfg-base-url').addEventListener('input', () => {
  syncProvider();
  resetModelSelect();
});

$('cfg-model-select').addEventListener('change', (e) => {
  if (e.target.value) $('cfg-model').value = e.target.value;
});

$('btn-fetch-models').addEventListener('click', async () => {
  const msg = $('cfg-msg');
  const btn = $('btn-fetch-models');
  msg.className = 'msg';
  msg.textContent = '正在获取模型列表…';
  btn.disabled = true;
  btn.textContent = '获取中…';
  try {
    const out = await post('/api/config/models', {
      base_url: $('cfg-base-url').value.trim(),
      api_key: $('cfg-api-key').value.trim()
    });
    const models = out.models || [];
    const sel = $('cfg-model-select');
    resetModelSelect();
    models.forEach((m) => {
      const opt = document.createElement('option');
      opt.value = m.id;
      opt.textContent = m.id;
      sel.appendChild(opt);
    });
    sel.classList.remove('hidden');
    if (models.length) {
      msg.className = 'msg ok';
      msg.textContent = `已获取 ${models.length} 个模型，请选择`;
    } else {
      msg.textContent = '未获取到模型，请手动填写';
    }
  } catch (e) {
    resetModelSelect();
    msg.textContent = `获取模型失败：${e.message}`;
  } finally {
    btn.disabled = false;
    btn.textContent = '获取模型';
  }
});

$('btn-test-config').addEventListener('click', async () => {
  const msg = $('cfg-msg');
  msg.className = 'msg';
  msg.textContent = '正在测试连接…';
  const btn = $('btn-test-config');
  btn.disabled = true;
  try {
    const out = await post('/api/config/test', {
      base_url: $('cfg-base-url').value.trim(),
      model: $('cfg-model').value.trim(),
      api_key: $('cfg-api-key').value.trim()
    });
    if (out.ok) {
      msg.className = 'msg ok';
      msg.textContent = `连接成功，${out.latency_ms} ms（记得点保存）`;
    } else {
      msg.textContent = `连接失败：${out.error || '未知错误'}`;
    }
  } catch (e) {
    msg.textContent = e.message;
  } finally {
    btn.disabled = false;
  }
});

$('btn-save-config').addEventListener('click', async () => {
  const msg = $('cfg-msg');
  msg.className = 'msg';
  msg.textContent = '';
  const btn = $('btn-save-config');
  btn.disabled = true;
  try {
    await post('/api/config', {
      base_url: $('cfg-base-url').value.trim(),
      model: $('cfg-model').value.trim(),
      api_key: $('cfg-api-key').value.trim()
    });
    await loadConfig();
    closeSettings();
    showToast('模型设置已保存');
  } catch (e) {
    msg.textContent = e.message;
  } finally {
    btn.disabled = false;
  }
});

loadConfig().catch((e) => setJobStatus('error', e.message));
loadBooks().then((books) => {
  if (books.length) selectBook(books[0].id);
}).catch((e) => {
  setJobStatus('error', e.message);
});
