// 用户工作台逻辑
'use strict';

let ME = null;
let todoItems = [];   // [{doc, from, doc_id}]
let mineItems = [];   // [{doc, doc_id}]
let historyItems = []; // [{doc, doc_id, my_touches, status, holder, ...}] 经手历史
let users = [];       // 可转交的用户列表
let detailDocId = null;
let historyDetailDocId = null;

const todoSel = makeSelector();
const mineSel = makeSelector();
todoSel.syncBar = () => {
  document.querySelector('#todoCount').textContent = '已选 ' + todoSel.ids.size + ' 项';
};
mineSel.syncBar = () => {
  document.querySelector('#mineCount').textContent = '已选 ' + mineSel.ids.size + ' 项';
};

let tabs = { todos: 'todos', mine: 'mine' };
let currentTab = 'todos';

function switchTab(name) {
  currentTab = name;
  document.querySelectorAll('.tabs .tab').forEach(t => t.classList.toggle('active', t.dataset.tab === name));
  document.querySelector('#panel-reg').classList.toggle('active', name === 'reg');
  document.querySelector('#panel-todos').classList.toggle('active', name === 'todos');
  document.querySelector('#panel-mine').classList.toggle('active', name === 'mine');
  document.querySelector('#panel-history').classList.toggle('active', name === 'history');
}

document.querySelectorAll('.tabs .tab').forEach(t => {
  t.onclick = () => {
    switchTab(t.dataset.tab);
    // 进入经手历史时刷新，保证转交/接收/归档后的状态最新
    if (t.dataset.tab === 'history') loadMyHistory();
  };
});

function buildList(container, items, selector, filterText, detailElId, onClickDetail) {
  const q = filterText.trim().toLowerCase();
  const filtered = items.filter(it => {
    const d = it.doc;
    return !q || (d.title + ' ' + docNoText(d) + ' ' + d.issuing_unit).toLowerCase().includes(q);
  });
  if (!filtered.length) {
    container.innerHTML = '<div class="empty">' + (items.length ? '无匹配结果' : '暂无记录') + '</div>';
    updateSelectAllUI(selector);
    return;
  }
  selector.list = container;
  selector.rowData.clear();
  container.innerHTML = '';
  const isAdmin = ME.role === 'admin';
  filtered.forEach((it, i) => {
    const d = it.doc;
    const lt = it.latest;
    const lv = (lt && lt.status === 'accepted') ? holdLight(lt.created_at, isAdmin) : 'none';
    const el = document.createElement('div');
    el.className = 'list-item';
    el.style.setProperty('--i', i);
    el.innerHTML = `
      <input type="checkbox">
      ${holdDotHTML(lv, isAdmin)}
      <div class="meta">
        <div class="t">${escapeHtml(d.title)}</div>
        <div class="s">${escapeHtml(docNoText(d))} · ${escapeHtml(d.issuing_unit)}${it.from ? ' · 来自 ' + escapeHtml(it.from) : ''}</div>
      </div>
      ${clsTag(d.classification, d.class_years)}
      ${holdTagHTML(lv, isAdmin)}`;
    selector.rowData.set(el, d);
    const cb = el.querySelector('input[type=checkbox]');
    if (selector.ids.has(d.id)) { cb.checked = true; el.classList.add('selected'); }
    cb.addEventListener('change', () => selector.toggle(el, d));
    el.addEventListener('click', (e) => {
      if (e.target === cb) return;
      detailDocId = d.id;
      document.querySelectorAll(container.id === 'todoList' ? '#todoList .list-item' : '#mineList .list-item')
        .forEach(x => x.classList.remove('selected-active'));
      el.classList.add('selected-active');
      onClickDetail(it);
    });
    container.appendChild(el);
  });
  updateSelectAllUI(selector);
}

async function loadUsers() {
  try { users = await API.get('/api/users'); } catch (e) { users = []; }
}

// ---------- 待办 ----------
async function loadTodos() {
  try {
    todoItems = (await API.get('/api/todos')) || [];
    const q = document.querySelector('#todoSearch').value;
    buildList(document.querySelector('#todoList'), todoItems, todoSel, q, '#todoDetail', showTodoDetail);
    if (!document.querySelector('#todoDetail').dataset.loaded) {
      document.querySelector('#todoDetail').dataset.loaded = '1';
      if (!detailDocId && todoItems.length) {
        detailDocId = todoItems[0].doc.id;
        showTodoDetail(todoItems[0]);
      }
    } else if (detailDocId) {
      const it = todoItems.find(x => x.doc.id === detailDocId);
      if (it) showTodoDetail(it);
    }
  } catch (e) {
    toast(e.message, 'err');
  }
}

function renderTodoDetail(it) {
  const d = it.doc;
  const from = it.from ? '来自：' + escapeHtml(it.from) : '（系统登记）';
  document.querySelector('#todoDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${statusTag('pending')}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      <div class="k">来件来源</div><div class="v">${from}</div>
      ${docInfoRows(d)}
    </div>
    <div class="actions">
      <button class="btn btn-success" onclick="doReceive(${d.id})">接 收</button>
      <button class="btn btn-warn" onclick="doReject(${d.id})">拒收并转交</button>
    </div>`;
  document.querySelector('#todoAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="tdHist">加载中...</div>`;
  loadHistory(d.id, '#tdHist');
}

function showTodoDetail(it) {
  renderTodoDetail(it);
}

function doReceive(id) {
  API.post('/api/todos/batch-receive', { ids: [id] }).then(() => {
    toast('已接收', 'ok');
    detailDocId = null;
    todoSel.clear();
    loadTodos();
    loadMine();
  }).catch(e => toast(e.message, 'err'));
}

function doReject(id) {
  rejectTransferModal(users, [ME.id], (targetId, remark) => {
    API.post('/api/todos/batch-reject', { ids: [id], to_user_id: targetId, remark }).then(() => {
      toast('已拒收并转交', 'ok');
      detailDocId = null;
      todoSel.clear();
      loadTodos();
    }).catch(e => toast(e.message, 'err'));
  });
}

function batchReceive() {
  const ids = todoSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  API.post('/api/todos/batch-receive', { ids }).then(() => {
    toast('已批量接收 ' + ids.length + ' 份', 'ok');
    detailDocId = null;
    todoSel.clear();
    loadTodos();
    loadMine();
  }).catch(e => toast(e.message, 'err'));
}

function batchReject() {
  const ids = todoSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  rejectTransferModal(users, [ME.id], (targetId, remark) => {
    API.post('/api/todos/batch-reject', { ids, to_user_id: targetId, remark }).then(() => {
      toast('已批量拒收并转交', 'ok');
      detailDocId = null;
      todoSel.clear();
      loadTodos();
    }).catch(e => toast(e.message, 'err'));
  });
}

// ---------- 我的文件 ----------
async function loadMine() {
  try {
    mineItems = (await API.get('/api/docs')) || [];
    const q = document.querySelector('#mineSearch').value;
    buildList(document.querySelector('#mineList'), mineItems, mineSel, q, '#mineDetail', showMineDetail);
    renderMineRemind();
    if (!document.querySelector('#mineDetail').dataset.loaded && mineItems.length) {
      document.querySelector('#mineDetail').dataset.loaded = '1';
      if (!detailDocId) {
        detailDocId = mineItems[0].doc.id;
        showMineDetail(mineItems[0]);
      }
    }
  } catch (e) {
    toast(e.message, 'err');
  }
}

function showMineDetail(it) {
  const d = it.doc;
  document.querySelector('#mineDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${statusTag('accepted')}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>
    <div class="actions">
      <button class="btn" onclick="doTransfer(${d.id})">转 移</button>
    </div>`;
  document.querySelector('#mineAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="mnHist">加载中...</div>`;
  loadHistory(d.id, '#mnHist');
}

function doTransfer(id) {
  userSelectModal('转移文件', users, [ME.id], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids: [id], to_user_id: targetId }).then(() => {
      toast('已转移', 'ok');
      detailDocId = null;
      mineSel.clear();
      loadTodos();
      loadMine();
    }).catch(e => toast(e.message, 'err'));
  });
}

function batchTransfer() {
  const ids = mineSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  userSelectModal('批量转移文件', users, [ME.id], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids, to_user_id: targetId }).then(() => {
      toast('已批量转移 ' + ids.length + ' 份', 'ok');
      detailDocId = null;
      mineSel.clear();
      loadTodos();
      loadMine();
    }).catch(e => toast(e.message, 'err'));
  });
}

// ---------- 年底归还/归档提醒横幅 ----------
function renderMineRemind() {
  const el = document.querySelector('#mineRemind');
  if (!el) return;
  const isAdmin = ME.role === 'admin';
  const flagged = mineItems
    .filter(it => it.latest && it.latest.status === 'accepted')
    .map(it => ({ it, lv: holdLight(it.latest.created_at, isAdmin) }))
    .filter(x => x.lv !== 'none');
  const reds = flagged.filter(x => x.lv === 'red');
  const yellows = flagged.filter(x => x.lv === 'yellow');
  if (!flagged.length) { el.style.display = 'none'; return; }
  if (isAdmin) {
    // 管理员在工作台页面仅提示去后台整理归档
    el.className = 'remind-banner red';
    el.innerHTML = `<span>临近年底，您仍持有 <b>${flagged.length}</b> 份文件待整理，请归档。</span>
      <button class="btn btn-sm" onclick="location.href='/static/admin.html'">去管理后台归档</button>`;
  } else if (reds.length) {
    el.className = 'remind-banner red';
    el.innerHTML = `<span>已到年底，您仍有 <b>${reds.length}</b> 份文件未归还，请转回管理员统一归档。</span>
      <button class="btn btn-sm" onclick="mineReturnToAdmin()">一键转回管理员（${reds.length}）</button>`;
  } else {
    el.className = 'remind-banner yellow';
    el.innerHTML = `<span>您有 <b>${yellows.length}</b> 份文件持有超过1个月，请及时归还管理员。</span>
      <button class="btn btn-sm" onclick="mineReturnToAdmin()">一键转回管理员（${yellows.length}）</button>`;
  }
  el.style.display = 'flex';
}

// 一键把亮灯文件转回管理员（仅转回亮灯文件，其余不动）
function mineReturnToAdmin() {
  const isAdmin = ME.role === 'admin';
  const flagged = mineItems
    .filter(it => it.latest && it.latest.status === 'accepted')
    .filter(it => holdLight(it.latest.created_at, isAdmin) !== 'none');
  const ids = flagged.map(it => it.doc.id);
  if (!ids.length) { toast('当前没有需要归还的文件', 'err'); return; }
  const admin = users.find(u => u.role === 'admin');
  if (!admin) { toast('未找到管理员账号，请联系管理员', 'err'); return; }
  const mask = showModal('一键转回管理员', `
    <p>将 <b>${ids.length}</b> 份文件转回管理员（<b>${escapeHtml(admin.real_name)}</b>），由管理员统一归档？</p>
    <p style="margin-top:8px;color:var(--muted)">转回后文件移出「我的文件」，进入管理员的待办清单。</p>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn btn-warn" id="okReturn">确认转回</button>`);
  mask.querySelector('#okReturn').onclick = () => {
    API.post('/api/docs/batch-transfer', { ids, to_user_id: admin.id }).then(() => {
      mask.remove();
      toast('已转回管理员 ' + ids.length + ' 份', 'ok');
      detailDocId = null;
      mineSel.clear();
      loadTodos();
      loadMine();
    }).catch(e => toast(e.message, 'err'));
  };
}

// ---------- 历史 ----------
function loadHistory(docId, elSel) {
  API.get('/api/docs/' + docId).then(data => {
    const el = document.querySelector(elSel);
    if (el) el.innerHTML = timelineHTML(data.history);
  }).catch(e => {
    const el = document.querySelector(elSel);
    if (el) el.innerHTML = '<span style="color:var(--danger)">' + escapeHtml(e.message) + '</span>';
  });
}

// ---------- 经手历史 ----------
function buildHistoryList(container, items, q, onClick) {
  const query = q.trim().toLowerCase();
  const filtered = items.filter(it => {
    const d = it.doc;
    return !query || (d.title + ' ' + docNoText(d) + ' ' + d.issuing_unit).toLowerCase().includes(query);
  });
  if (!filtered.length) {
    container.innerHTML = '<div class="empty">' + (items.length ? '无匹配结果' : '暂无经手记录') + '</div>';
    return;
  }
  container.innerHTML = '';
  filtered.forEach((it, i) => {
    const d = it.doc;
    const last = it.my_touches && it.my_touches.length ? it.my_touches[it.my_touches.length - 1] : null;
    const el = document.createElement('div');
    el.className = 'list-item';
    el.style.setProperty('--i', i);
    el.innerHTML = `
      <div class="meta">
        <div class="t">${escapeHtml(d.title)}</div>
        <div class="s">${escapeHtml(docNoText(d))} · ${escapeHtml(d.issuing_unit)}${last ? ' · 最近经手：' + escapeHtml(last.action) + '（' + escapeHtml(last.created_at) + '）' : ''}</div>
      </div>
      ${clsTag(d.classification, d.class_years)}
      ${myHandledTag(it.my_touches)}`;
    el.addEventListener('click', () => {
      container.querySelectorAll('.list-item').forEach(x => x.classList.remove('selected-active'));
      el.classList.add('selected-active');
      onClick(it);
    });
    container.appendChild(el);
  });
}

function touchDesc(t) {
  const a = t.transfer.action;
  if (a === 'register') return '登记建档';
  if (a === 'receive') return '接收了文件';
  if (a === 'transfer') return '转交给 ' + (t.to_name ? escapeHtml(t.to_name) : '（未知）');
  if (a === 'reject') return '拒收该文件' + (t.transfer.remark ? '，拒收原因：' + escapeHtml(t.transfer.remark) : '');
  if (a === 'archive') return '文件被归档';
  return escapeHtml(a);
}

async function loadMyHistory() {
  try {
    historyItems = (await API.get('/api/history')) || [];
    buildHistoryList(document.querySelector('#historyList'), historyItems, document.querySelector('#historySearch').value, showHistoryDetail);
    const dEl = document.querySelector('#historyDetail');
    if (!dEl.dataset.loaded) {
      dEl.dataset.loaded = '1';
      if (historyItems.length) showHistoryDetail(historyItems[0]);
    } else if (historyDetailDocId) {
      const it = historyItems.find(x => x.doc_id === historyDetailDocId);
      if (it) showHistoryDetail(it);
    }
  } catch (e) {
    toast(e.message, 'err');
  }
}

function showHistoryDetail(it) {
  historyDetailDocId = it.doc_id;
  const d = it.doc;
  const touches = (it.my_touches || []).map((t, idx) => `
    <li style="--i:${idx}">
      <div class="time">${escapeHtml(t.created_at)} · ${escapeHtml(t.action)}</div>
      <div class="desc">${touchDesc(t)}</div>
    </li>`).join('');
  document.querySelector('#historyDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${myHandledTag(it.my_touches)}${it.holder ? ' · 当前持有人：' + escapeHtml(it.holder) : ''}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>`;
  document.querySelector('#historyAside').innerHTML = `
    <div class="section-title">我的经手记录（${(it.my_touches || []).length} 次）</div>
    <ul class="timeline">${touches || '<li><div class="desc" style="color:var(--muted)">无</div></li>'}</ul>
    <div class="section-title" style="margin-top:8px">完整流转时间线</div>
    <div id="histFullTimeline">加载中...</div>`;
  loadHistory(d.id, '#histFullTimeline');
}

// ---------- 文件登记 ----------
const CLASS = ['非密级', '内部', '秘密', '机密', '绝密'];

function fillClassOptions() {
  const sel = document.querySelector('#regClass');
  sel.innerHTML = CLASS.map(c => `<option value="${c}">${c}</option>`).join('');
  const ys = document.querySelector('#regClassYears');
  ys.innerHTML = Array.from({ length: 11 }, (_, i) =>
    `<option value="${i}">${i === 0 ? '不限（不显示年限）' : i + '年'}</option>`).join('');
  ys.value = '0';
}

async function fillUnitOptions() {
  try {
    const units = (await API.get('/api/units')) || [];
    let opts = '<option value="">（请在下方手动输入）</option>';
    units.forEach(u => { opts += `<option value="${escapeHtml(u.name)}">${escapeHtml(u.name)}</option>`; });
    document.querySelector('#regUnitSel').innerHTML = opts;
    document.querySelector('#regUnitSel').value = '';
  } catch (e) { /* ignore */ }
}

document.querySelector('#regUnitSel').addEventListener('change', () => {
  const v = document.querySelector('#regUnitSel').value;
  document.querySelector('#regManualUnitWrap').style.display = v ? 'none' : '';
});

function defaultRegForm() {
  const t = new Date();
  const y = t.getFullYear();
  const m = String(t.getMonth() + 1).padStart(2, '0');
  const d = String(t.getDate()).padStart(2, '0');
  document.querySelector('#regReceiveDate').value = y + '-' + m + '-' + d;
  document.querySelector('#regYear').value = y;
  document.querySelector('#regSeq').value = '';
  document.querySelector('#regCopies').value = 1;
  document.querySelector('#regTitle').value = '';
  document.querySelector('#regNotes').value = '';
  document.querySelector('#regClassYears').value = '0';
  document.querySelector('#regManualUnit').value = '';
  document.querySelector('#regUnitSel').value = '';
  document.querySelector('#regManualUnitWrap').style.display = '';
  document.querySelector('#regResult').style.display = 'none';
}

function resetRegister() {
  defaultRegForm();
  toast('已清空', 'ok');
}

async function submitRegister() {
  const unit = document.querySelector('#regUnitSel').value || document.querySelector('#regManualUnit').value.trim();
  const body = {
    receive_date: document.querySelector('#regReceiveDate').value,
    issuing_unit: unit,
    issue_year: document.querySelector('#regYear').value,
    issue_seq: document.querySelector('#regSeq').value.trim(),
    copies: parseInt(document.querySelector('#regCopies').value, 10) || 1,
    title: document.querySelector('#regTitle').value.trim(),
    classification: document.querySelector('#regClass').value,
    class_years: parseInt(document.querySelector('#regClassYears').value, 10) || 0,
    notes: document.querySelector('#regNotes').value.trim(),
  };
  if (!body.title) { toast('请填写文件标题', 'err'); return; }
  if (!body.issuing_unit) { toast('请选择或输入来文单位', 'err'); return; }
  if (!body.issue_year) { toast('请填写发文年份', 'err'); return; }
  if (!body.issue_seq) { toast('请填写发文序号', 'err'); return; }
  try {
    const data = await API.post('/api/docs', body);
    const el = document.querySelector('#regResult');
    el.style.display = '';
    el.innerHTML = `✅ 登记成功：${escapeHtml(data.doc_no)} 共 ${data.count} 份，已进入您的「我的文件」，可在此查看并转移。`;
    toast('登记成功', 'ok');
    defaultRegForm();
    await loadMine();
    switchTab('mine'); // 跳转「我的文件」标签页，展示刚登记的文件
  } catch (e) {
    toast(e.message, 'err');
  }
}

// ---------- 搜索 ----------
document.querySelector('#todoSearch').addEventListener('input', debounce(() => loadTodos()));
document.querySelector('#mineSearch').addEventListener('input', debounce(() => loadMine()));
document.querySelector('#historySearch').addEventListener('input', debounce(() => loadMyHistory()));

// ---------- init ----------
(async () => {
  try {
    ME = await fetchMe();
    if (!ME) { location.href = '/static/login.html'; return; }
    renderTopbar(ME);
    await loadUsers();
    fillClassOptions();
    fillUnitOptions();
    defaultRegForm();
    await loadTodos();
    await loadMine();
    await loadMyHistory();
  } catch (e) {
    location.href = '/static/login.html';
  }
})();