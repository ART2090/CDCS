// 管理后台逻辑
'use strict';

let ME = null;
let allUsers = [];
let flowItems = [];
let detailDocId = null;

let adminTodos = [];   // [{doc, from, doc_id}] 其他用户转来、待管理员处理的文件
let adminMine = [];    // [{doc, doc_id}] 管理员登记或接收后持有的文件
let adminDetailDocId = null;
let adminHistoryItems = [];  // [{doc, doc_id, my_touches, status, holder, ...}] 管理员经手历史
let adminHistoryDetailDocId = null;

const flowSel = makeSelector();
flowSel.syncBar = () => {
  document.querySelector('#flowCount').textContent = '已选 ' + flowSel.ids.size + ' 项';
};

const adminTodoSel = makeSelector();
adminTodoSel.syncBar = () => {
  document.querySelector('#adminTodoCount').textContent = '已选 ' + adminTodoSel.ids.size + ' 项';
};

const adminMineSel = makeSelector();
adminMineSel.syncBar = () => {
  document.querySelector('#adminMineCount').textContent = '已选 ' + adminMineSel.ids.size + ' 项';
};

// ---------- tabs ----------
document.querySelectorAll('.tabs .tab').forEach(t => {
  t.onclick = () => {
    document.querySelectorAll('.tabs .tab').forEach(x => x.classList.toggle('active', x === t));
    document.querySelectorAll('.panel').forEach(p => p.classList.remove('active'));
    document.querySelector('#panel-' + t.dataset.tab).classList.add('active');
    if (t.dataset.tab === 'flow') loadFlow();
    if (t.dataset.tab === 'others') enterOthers();
    if (t.dataset.tab === 'todos') loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    if (t.dataset.tab === 'mine') loadAdminMine(document.querySelector('#adminMineSearch').value);
    if (t.dataset.tab === 'history') loadAdminMyHistory(document.querySelector('#adminHistorySearch').value);
  };
});

function setTab(name) {
  const tab = document.querySelector(`.tabs .tab[data-tab="${name}"]`);
  if (tab) tab.click();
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
    const units = (await API.get('/api/admin/units')) || [];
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
    loadFlow();
    setTab('mine'); // 跳转「我的文件」标签页，展示刚登记的文件
  } catch (e) {
    toast(e.message, 'err');
  }
}

// ---------- 流转总览 ----------
// 流转总览「全选」默认跳过已归档文件（已归档行仍可手动单个勾选）
function flowRowSelectable(row) {
  return !row.querySelector('.tag.archived');
}

function buildFlowList(q) {
  const list = document.querySelector('#flowList');
  const query = q.trim().toLowerCase();
  const filtered = flowItems.filter(it => {
    const d = it.doc;
    return !query || (d.title + ' ' + docNoText(d) + ' ' + d.issuing_unit + ' ' + it.holder).toLowerCase().includes(query);
  });
  if (!filtered.length) {
    list.innerHTML = '<div class="empty">' + (flowItems.length ? '无匹配结果' : '暂无文件登记记录') + '</div>';
    updateSelectAllUI(flowSel);
    return;
  }
  flowSel.list = list;
  list.innerHTML = '';
  filtered.forEach((it, i) => {
    const d = it.doc;
    const el = document.createElement('div');
    el.className = 'list-item';
    el.style.setProperty('--i', i);
    el.innerHTML = `
      <input type="checkbox">
      ${it._monitorOverdue ? holdDotHTML('yellow', false) : (it._monitorRed ? holdDotHTML('red', true) : '')}
      <div class="meta">
        <div class="t">${escapeHtml(d.title)}</div>
        <div class="s">${escapeHtml(docNoText(d))} · ${escapeHtml(d.issuing_unit)}${it.holder ? ' · 持有人：' + escapeHtml(it.holder) : ''}</div>
      </div>
      ${clsTag(d.classification, d.class_years)}
      ${statusTag(it.status)}
      ${it._monitorOverdue ? holdTagHTML('yellow', false) : (it._monitorRed ? holdTagHTML('red', true) : '')}`;
    flowSel.rowData.set(el, d);
    const cb = el.querySelector('input[type=checkbox]');
    if (flowSel.ids.has(d.id)) { cb.checked = true; el.classList.add('selected'); }
    cb.addEventListener('change', () => flowSel.toggle(el, d));
    el.addEventListener('click', (e) => {
      if (e.target === cb) return;
      detailDocId = d.id;
      list.querySelectorAll('.list-item').forEach(x => x.classList.remove('selected-active'));
      el.classList.add('selected-active');
      showFlowDetail(d.id);
    });
    list.appendChild(el);
  });
  updateSelectAllUI(flowSel);
}

async function loadFlow() {
  try {
    flowItems = (await API.get('/api/admin/flow')) || [];
    // 超期监控：用户持有>1个月=>黄灯；管理员持有且已到年底=>红灯（提醒归档）
    flowItems.forEach(it => {
      const held = it.status === 'accepted' && it.latest && it.latest.status === 'accepted';
      it._monitorOverdue = !!(held && it.holder_role && it.holder_role !== 'admin' && holdDays(it.latest.created_at) > 30);
      it._monitorRed = !!(held && it.holder_role === 'admin' && holdLight(it.latest.created_at, true) === 'red');
    });
    buildFlowList(document.querySelector('#flowSearch').value);
    renderFlowRemind();
    if (detailDocId && flowItems.some(it => it.doc.id === detailDocId)) {
      showFlowDetail(detailDocId);
    }
  } catch (e) {
    toast(e.message, 'err');
  }
}

// 流转总览顶部提醒横幅（红=待归档、黄=用户超期未归还，红色优先）
function renderFlowRemind() {
  const el = document.querySelector('#flowRemind');
  if (!el) return;
  const myReds = flowItems.filter(x => x._monitorRed).length;
  const userYellows = flowItems.filter(x => x._monitorOverdue).length;
  let msg = '';
  let cls = '';
  if (myReds) {
    cls = 'red';
    msg = `已到年底，您持有 <b>${myReds}</b> 份文件待整理归档，可在下方勾选后「批量归档」。`;
  } else if (userYellows) {
    cls = 'yellow';
    msg = `有 <b>${userYellows}</b> 份文件被用户持有超过1个月未归还，请提醒相关用户及时转回管理员。`;
  }
  if (!msg) { el.style.display = 'none'; return; }
  el.className = 'remind-banner ' + cls;
  el.innerHTML = `<span>${msg}</span>`;
  el.style.display = 'flex';
}

function showFlowDetail(docId) {
  const it = flowItems.find(x => x.doc.id === docId);
  if (!it) return;
  const d = it.doc;
  document.querySelector('#flowDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${statusTag(it.status)} ${it.holder ? '· 持有人：' + escapeHtml(it.holder) : ''}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>
    <div class="actions">
      ${it.status !== 'archived' ? `<button class="btn" style="background:var(--primary-light)" onclick="flowDetailTransfer(${d.id})">转 移</button>
      <button class="btn btn-warn" onclick="flowDetailArchive([${d.id}])">归档</button>` : ''}
    </div>`;
  document.querySelector('#flowAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="fHist">加载中...</div>`;
  API.get('/api/docs/' + d.id).then(data => {
    document.querySelector('#fHist').innerHTML = timelineHTML(data.history);
  }).catch(e => {
    document.querySelector('#fHist').innerHTML = '<span style="color:var(--danger)">' + escapeHtml(e.message) + '</span>';
  });
}

function flowListUsers() {
  return allUsers;
}

function flowDetailTransfer(docId) {
  userSelectModal('转移文件', flowListUsers(), [], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids: [docId], to_user_id: targetId }).then(() => {
      toast('已转移', 'ok');
      flowSel.clear();
      loadFlow();
    }).catch(e => toast(e.message, 'err'));
  });
}

function flowBatchTransfer() {
  const ids = flowSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  userSelectModal('批量转移文件', flowListUsers(), [], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids, to_user_id: targetId }).then(() => {
      toast('已批量转移 ' + ids.length + ' 份', 'ok');
      flowSel.clear();
      loadFlow();
    }).catch(e => toast(e.message, 'err'));
  });
}

function flowDetailArchive(ids) {
  doArchive(ids);
}

function flowBatchArchive() {
  const ids = flowSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  doArchive(ids);
}

function doArchive(ids) {
  const mask = showModal('确认归档', `
    <p>将对 <b>${ids.length}</b> 份文件生成文件移交手续。</p>
    <p style="margin-top:8px;color:var(--muted)">生成后请打印 A4 竖版手续，随文件线下移交接收部门（保密室/档案室）。</p>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn btn-warn" id="okArchive">生成移交手续</button>`);
  mask.querySelector('#okArchive').onclick = () => {
    API.post('/api/admin/batch-archive', { ids }).then(data => {
      mask.remove();
      toast('文件移交手续已生成', 'ok');
      window.open('/static/print_archive.html?id=' + data.archive.id, '_blank');
      flowSel.clear();
      loadFlow();
      loadArchives();
    }).catch(e => toast(e.message, 'err'));
  };
}

// ---------- 待办清单 & 我的文件（管理员也参与流转：可接收、可转移） ----------
function buildAdminList(listId, items, selector, q, onClickDetail) {
  const list = document.querySelector('#' + listId);
  const query = q.trim().toLowerCase();
  const filtered = items.filter(it => {
    const d = it.doc;
    return !query || (d.title + ' ' + docNoText(d) + ' ' + d.issuing_unit + (it.from ? ' ' + it.from : '')).toLowerCase().includes(query);
  });
  if (!filtered.length) {
    list.innerHTML = '<div class="empty">' + (items.length ? '无匹配结果' : '暂无记录') + '</div>';
    updateSelectAllUI(selector);
    return;
  }
  selector.list = list;
  selector.rowData.clear();
  list.innerHTML = '';
  filtered.forEach((it, i) => {
    const d = it.doc;
    const lt = it.latest;
    const lv = (lt && lt.status === 'accepted') ? holdLight(lt.created_at, true) : 'none';
    const el = document.createElement('div');
    el.className = 'list-item';
    el.style.setProperty('--i', i);
    el.innerHTML = `
      <input type="checkbox">
      ${holdDotHTML(lv, true)}
      <div class="meta">
        <div class="t">${escapeHtml(d.title)}</div>
        <div class="s">${escapeHtml(docNoText(d))} · ${escapeHtml(d.issuing_unit)}${it.from ? ' · 来自 ' + escapeHtml(it.from) : ''}</div>
      </div>
      ${clsTag(d.classification, d.class_years)}
      ${holdTagHTML(lv, true)}`;
    selector.rowData.set(el, d);
    const cb = el.querySelector('input[type=checkbox]');
    if (selector.ids.has(d.id)) { cb.checked = true; el.classList.add('selected'); }
    cb.addEventListener('change', () => selector.toggle(el, d));
    el.addEventListener('click', (e) => {
      if (e.target === cb) return;
      list.querySelectorAll('.list-item').forEach(x => x.classList.remove('selected-active'));
      el.classList.add('selected-active');
      onClickDetail(it);
    });
    list.appendChild(el);
  });
  updateSelectAllUI(selector);
}

async function loadAdminTodos(q) {
  try {
    adminTodos = (await API.get('/api/todos')) || [];
    buildAdminList('adminTodoList', adminTodos, adminTodoSel, q || '', showAdminTodoDetail);
    const dEl = document.querySelector('#adminTodoDetail');
    if (!dEl.dataset.loaded) {
      dEl.dataset.loaded = '1';
      if (adminTodos.length) showAdminTodoDetail(adminTodos[0]);
    } else if (adminDetailDocId) {
      const it = adminTodos.find(x => x.doc.id === adminDetailDocId);
      if (it) showAdminTodoDetail(it);
    }
  } catch (e) { toast(e.message, 'err'); }
}

function showAdminTodoDetail(it) {
  adminDetailDocId = it.doc.id;
  const d = it.doc;
  const from = it.from ? '来自：' + escapeHtml(it.from) : '（系统登记）';
  document.querySelector('#adminTodoDetail').innerHTML = `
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
      <button class="btn btn-success" onclick="adminDoReceive(${d.id})">接 收</button>
      <button class="btn btn-warn" onclick="adminDoReject(${d.id})">拒收并转交</button>
    </div>`;
  document.querySelector('#adminTodoAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="admTodoHist">加载中...</div>`;
  loadAdminHistory(d.id, '#admTodoHist');
}

async function loadAdminMine(q) {
  try {
    adminMine = (await API.get('/api/docs')) || [];
    buildAdminList('adminMineList', adminMine, adminMineSel, q || '', showAdminMineDetail);
    renderAdminMineRemind();
    const dEl = document.querySelector('#adminMineDetail');
    if (!dEl.dataset.loaded) {
      dEl.dataset.loaded = '1';
      if (adminMine.length) showAdminMineDetail(adminMine[0]);
    } else if (adminDetailDocId) {
      const it = adminMine.find(x => x.doc.id === adminDetailDocId);
      if (it) showAdminMineDetail(it);
    }
  } catch (e) { toast(e.message, 'err'); }
}

// 管理员「我的文件」提醒横幅：自身持有且到年底 => 红灯，引导去流转总览归档
function renderAdminMineRemind() {
  const el = document.querySelector('#adminMineRemind');
  if (!el) return;
  const n = adminMine
    .filter(it => it.latest && it.latest.status === 'accepted' && holdLight(it.latest.created_at, true) === 'red')
    .length;
  if (!n) { el.style.display = 'none'; return; }
  el.className = 'remind-banner red';
  el.innerHTML = `<span>临近年底，您仍持有 <b>${n}</b> 份文件未归档，请整理并在「流转总览」中统一归档。</span>
    <button class="btn btn-sm" onclick="setTab('flow')">去流转总览归档</button>`;
  el.style.display = 'flex';
}

function showAdminMineDetail(it) {
  adminDetailDocId = it.doc.id;
  const d = it.doc;
  document.querySelector('#adminMineDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${statusTag('accepted')}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>
    <div class="actions">
      <button class="btn" style="background:var(--primary-light)" onclick="adminDoTransfer(${d.id})">转 移</button>
    </div>`;
  document.querySelector('#adminMineAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="admMineHist">加载中...</div>`;
  loadAdminHistory(d.id, '#admMineHist');
}

function loadAdminHistory(docId, elSel) {
  API.get('/api/docs/' + docId).then(data => {
    const el = document.querySelector(elSel);
    if (el) el.innerHTML = timelineHTML(data.history);
  }).catch(e => {
    const el = document.querySelector(elSel);
    if (el) el.innerHTML = '<span style="color:var(--danger)">' + escapeHtml(e.message) + '</span>';
  });
}

function clearAdminDetail(sel) {
  adminDetailDocId = null;
  const el = document.querySelector(sel);
  if (el) el.innerHTML = '<div class="empty">请选择左侧文件查看详细信息</div>';
  // 时间线栏同步复位
  const pair = { '#adminTodoDetail': '#adminTodoAside', '#adminMineDetail': '#adminMineAside' };
  const aside = document.querySelector(pair[sel]);
  if (aside) aside.innerHTML = '<div class="empty">请选择左侧文件查看流转时间线</div>';
}

function adminDoReceive(id) {
  API.post('/api/todos/batch-receive', { ids: [id] }).then(() => {
    toast('已接收，文件已进入「我的文件」', 'ok');
    clearAdminDetail('#adminTodoDetail');
    adminTodoSel.clear();
    loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    loadAdminMine(document.querySelector('#adminMineSearch').value);
  }).catch(e => toast(e.message, 'err'));
}

function adminDoReject(id) {
  rejectTransferModal(allUsers, [ME.id], (targetId, remark) => {
    API.post('/api/todos/batch-reject', { ids: [id], to_user_id: targetId, remark }).then(() => {
      toast('已拒收并转交', 'ok');
      clearAdminDetail('#adminTodoDetail');
      adminTodoSel.clear();
      loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    }).catch(e => toast(e.message, 'err'));
  });
}

function adminBatchReceive() {
  const ids = adminTodoSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  API.post('/api/todos/batch-receive', { ids }).then(() => {
    toast('已批量接收 ' + ids.length + ' 份，已进入「我的文件」', 'ok');
    clearAdminDetail('#adminTodoDetail');
    adminTodoSel.clear();
    loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    loadAdminMine(document.querySelector('#adminMineSearch').value);
  }).catch(e => toast(e.message, 'err'));
}

function adminBatchReject() {
  const ids = adminTodoSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  rejectTransferModal(allUsers, [ME.id], (targetId, remark) => {
    API.post('/api/todos/batch-reject', { ids, to_user_id: targetId, remark }).then(() => {
      toast('已批量拒收并转交 ' + ids.length + ' 份', 'ok');
      clearAdminDetail('#adminTodoDetail');
      adminTodoSel.clear();
      loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    }).catch(e => toast(e.message, 'err'));
  });
}

function adminDoTransfer(id) {
  userSelectModal('转移文件', allUsers, [ME.id], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids: [id], to_user_id: targetId }).then(() => {
      toast('已转移', 'ok');
      clearAdminDetail('#adminMineDetail');
      adminMineSel.clear();
      loadAdminMine(document.querySelector('#adminMineSearch').value);
      loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    }).catch(e => toast(e.message, 'err'));
  });
}

function adminBatchTransfer() {
  const ids = adminMineSel.idsArray();
  if (!ids.length) { toast('请先勾选文件', 'err'); return; }
  userSelectModal('批量转移文件', allUsers, [ME.id], (targetId) => {
    API.post('/api/docs/batch-transfer', { ids, to_user_id: targetId }).then(() => {
      toast('已批量转移 ' + ids.length + ' 份', 'ok');
      clearAdminDetail('#adminMineDetail');
      adminMineSel.clear();
      loadAdminMine(document.querySelector('#adminMineSearch').value);
      loadAdminTodos(document.querySelector('#adminTodoSearch').value);
    }).catch(e => toast(e.message, 'err'));
  });
}

// ---------- 经手历史（管理员经手过的全部文件） ----------
function buildAdminHistoryList(container, items, q, onClick) {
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

function adminTouchDesc(t) {
  const a = t.transfer.action;
  if (a === 'register') return '登记建档';
  if (a === 'receive') return '接收了文件';
  if (a === 'transfer') return '转交给 ' + (t.to_name ? escapeHtml(t.to_name) : '（未知）');
  if (a === 'reject') return '拒收该文件' + (t.transfer.remark ? '，拒收原因：' + escapeHtml(t.transfer.remark) : '');
  if (a === 'archive') return '文件被归档';
  return escapeHtml(a);
}

async function loadAdminMyHistory(q) {
  try {
    adminHistoryItems = (await API.get('/api/history')) || [];
    buildAdminHistoryList(document.querySelector('#adminHistoryList'), adminHistoryItems, q || '', showAdminHistoryDetail);
    const dEl = document.querySelector('#adminHistoryDetail');
    if (!dEl.dataset.loaded) {
      dEl.dataset.loaded = '1';
      if (adminHistoryItems.length) showAdminHistoryDetail(adminHistoryItems[0]);
    } else if (adminHistoryDetailDocId) {
      const it = adminHistoryItems.find(x => x.doc_id === adminHistoryDetailDocId);
      if (it) showAdminHistoryDetail(it);
    }
  } catch (e) { toast(e.message, 'err'); }
}

function showAdminHistoryDetail(it) {
  adminHistoryDetailDocId = it.doc_id;
  const d = it.doc;
  const touches = (it.my_touches || []).map((t, idx) => `
    <li style="--i:${idx}">
      <div class="time">${escapeHtml(t.created_at)} · ${escapeHtml(t.action)}</div>
      <div class="desc">${adminTouchDesc(t)}</div>
    </li>`).join('');
  document.querySelector('#adminHistoryDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${myHandledTag(it.my_touches)}${it.holder ? ' · 当前持有人：' + escapeHtml(it.holder) : ''}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>`;
  document.querySelector('#adminHistoryAside').innerHTML = `
    <div class="section-title">我的经手记录（${(it.my_touches || []).length} 次）</div>
    <ul class="timeline">${touches || '<li><div class="desc" style="color:var(--muted)">无</div></li>'}</ul>
    <div class="section-title" style="margin-top:8px">完整流转时间线</div>
    <div id="admHistFullTimeline">加载中...</div>`;
  loadAdminHistory(d.id, '#admHistFullTimeline');
}

// ---------- 他人文件（查看其他用户持有的文件） ----------
let othersSelectedUserId = 0;

async function enterOthers() {
  if (!allUsers.length) await loadUsers();
  if (!flowItems.length) await loadFlow();
  const sel = document.querySelector('#othersUserSel');
  if (sel.options.length <= 1) {
    const prev = othersSelectedUserId;
    fillOthersUserSel();
    if (prev) sel.value = String(prev);
  }
  renderOthers();
}

function fillOthersUserSel() {
  const sel = document.querySelector('#othersUserSel');
  sel.innerHTML = '<option value="">选择用户……</option>' + allUsers
    .filter(u => u.role !== 'admin')
    .map(u => `<option value="${u.id}">${escapeHtml(u.real_name)}（${escapeHtml(u.username)}）</option>`)
    .join('');
}

function renderOthers() {
  const uid = parseInt(document.querySelector('#othersUserSel').value, 10) || 0;
  othersSelectedUserId = uid;
  const detail = document.querySelector('#othersDetail');
  const aside = document.querySelector('#othersAside');
  if (!uid) {
    document.querySelector('#othersList').innerHTML = '<div class="empty">请先在上方选择要查看的用户</div>';
    detail.innerHTML = '<div class="empty">请选择左侧文件查看详细信息</div>';
    aside.innerHTML = '<div class="empty">请选择左侧文件查看流转时间线</div>';
    return;
  }
  const query = (document.querySelector('#othersSearch').value || '').trim().toLowerCase();
  const items = flowItems.filter(it => it.holder_id === uid && (!query ||
    (it.doc.title + ' ' + docNoText(it.doc) + ' ' + it.doc.issuing_unit).toLowerCase().includes(query)));
  document.querySelector('#othersList').innerHTML = items.map((it, i) => {
    const d = it.doc;
    return `<div class="list-item" style="--i:${i}" onclick="showOthersDetail(${d.id}, this)">
      <div class="meta">
        <div class="t">${escapeHtml(d.title)}</div>
        <div class="s">${escapeHtml(docNoText(d))} · ${escapeHtml(d.issuing_unit)}${it.holder ? ' · 持有人：' + escapeHtml(it.holder) : ''}</div>
      </div>
      ${clsTag(d.classification, d.class_years)}
      ${statusTag(it.status)}
    </div>`;
  }).join('') || '<div class="empty">' + (query ? '无匹配结果' : '该用户当前无持有文件') + '</div>';
}

function showOthersDetail(docId, el) {
  document.querySelectorAll('#othersList .list-item').forEach(x => x.classList.remove('selected-active'));
  if (el) el.classList.add('selected-active');
  const it = flowItems.find(x => x.doc.id === docId);
  if (!it) return;
  const d = it.doc;
  document.querySelector('#othersDetail').innerHTML = `
    <div class="detail-head">
      <h3>${escapeHtml(d.title)} ${clsTag(d.classification, d.class_years)}</h3>
      <span>${statusTag(it.status)} ${it.holder ? '· 持有人：' + escapeHtml(it.holder) : ''}</span>
    </div>
    <div class="kv">
      <div class="k" style="--i:0">文件编号</div><div class="v" style="--i:0">${escapeHtml(docNoText(d))}</div>
      ${docInfoRows(d)}
    </div>`;
  document.querySelector('#othersAside').innerHTML = `
    <div class="section-title">流转时间线</div>
    <div id="oHist">加载中...</div>`;
  API.get('/api/docs/' + d.id).then(data => {
    document.querySelector('#oHist').innerHTML = timelineHTML(data.history);
  }).catch(e => {
    document.querySelector('#oHist').innerHTML = '<span style="color:var(--danger)">' + escapeHtml(e.message) + '</span>';
  });
}

// ---------- 白名单 ----------
async function loadWhitelistMode() {
  try {
    const data = await API.get('/api/admin/whitelist/mode');
    document.querySelector('#wlModeSwitch').checked = data.enabled;
    renderWLMode(data.enabled);
  } catch (e) { toast(e.message, 'err'); }
}

function renderWLMode(on) {
  document.querySelector('#wlModeText').innerHTML = on
    ? '<span class="badge-on">已开启（严格模式）</span>'
    : '<span class="badge-off">未开启</span>';
}

document.querySelector('#wlModeSwitch').addEventListener('change', async (e) => {
  const on = e.target.checked;
  renderWLMode(on);
  if (on) {
    const mask = showModal('开启IP白名单严格模式', `
      <p>开启后，<b>除管理员外</b>只有白名单内的IP可以访问系统，且登录账号必须与该IP绑定一致。</p>
      <p style="margin-top:8px;color:var(--danger)">请确保所需人员的IP已加入白名单，否则他们将无法访问系统。</p>
    `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
        <button class="btn" id="okMode">确认开启</button>`);
    mask.querySelector('#okMode').onclick = async () => {
      try {
        await API.put('/api/admin/whitelist/mode', { enabled: true });
        mask.remove();
        toast('已开启白名单严格模式', 'ok');
      } catch (err) {
        document.querySelector('#wlModeSwitch').checked = false;
        renderWLMode(false);
        mask.remove();
        toast(err.message, 'err');
      }
    };
    // 用户取消时回退开关状态
    mask.querySelector('.close-x').addEventListener('click', () => {
      document.querySelector('#wlModeSwitch').checked = false;
      renderWLMode(false);
    });
  } else {
    const mask = showModal('关闭IP白名单严格模式', `<p>关闭后所有IP均可访问系统。确定关闭吗？</p>`,
      `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
       <button class="btn btn-danger" id="okModeOff">确认关闭</button>`);
    mask.querySelector('#okModeOff').onclick = async () => {
      try {
        await API.put('/api/admin/whitelist/mode', { enabled: false });
        mask.remove();
        toast('已关闭白名单严格模式', 'ok');
      } catch (err) {
        document.querySelector('#wlModeSwitch').checked = true;
        renderWLMode(true);
        mask.remove();
        toast(err.message, 'err');
      }
    };
    mask.querySelector('.close-x').addEventListener('click', () => {
      document.querySelector('#wlModeSwitch').checked = true;
      renderWLMode(true);
    });
  }
});

async function loadWhitelist() {
  try {
    const list = (await API.get('/api/admin/whitelist')) || [];
    const tbody = document.querySelector('#wlTable');
    tbody.innerHTML = list.map((w, i) => `
      <tr style="--i:${i}">
        <td>${w.id}</td>
        <td>${escapeHtml(w.ip)}</td>
        <td>${w.user_id ? escapeHtml((w.real_name || '') + ' (' + (w.username || '') + ')') : '<span style="color:var(--muted)">未绑定（注册时自动绑定）</span>'}</td>
        <td>${escapeHtml(w.remark)}</td>
        <td>${escapeHtml(w.created_at)}</td>
        <td>
          <button class="btn btn-sm btn-outline" onclick="editWhitelist(${w.id})">编辑</button>
          <button class="btn btn-sm btn-danger" onclick="deleteWhitelist(${w.id})">删除</button>
        </td>
      </tr>`).join('') || '<tr><td colspan="6" style="text-align:center;color:var(--muted)">暂无白名单条目</td></tr>';
  } catch (e) { toast(e.message, 'err'); }
}

async function addWhitelist() {
  const ip = document.querySelector('#wlIP').value.trim();
  const uid = document.querySelector('#wlUser').value;
  const remark = document.querySelector('#wlRemark').value.trim();
  if (!ip) { toast('请填写IP地址', 'err'); return; }
  const body = { ip, remark };
  if (uid) body.user_id = parseInt(uid, 10);
  try {
    await API.post('/api/admin/whitelist', body);
    document.querySelector('#wlIP').value = '';
    document.querySelector('#wlRemark').value = '';
    toast('已添加', 'ok');
    loadWhitelist();
  } catch (e) { toast(e.message, 'err'); }
}

function editWhitelist(id) {
  API.get('/api/admin/whitelist').then(list => {
    const w = list.find(x => x.id === id);
    if (!w) return;
    const opts = allUsers.map(u => `<option value="${u.id}" ${w.user_id === u.id ? 'selected' : ''}>${escapeHtml(u.real_name)}（${escapeHtml(u.username)}）</option>`).join('');
    const mask = showModal('编辑白名单条目', `
      <div class="form-item"><label>IP地址</label><input type="text" id="ewIP" value="${escapeHtml(w.ip)}"></div>
      <div class="form-item"><label>绑定用户</label>
        <select id="ewUser"><option value="">（不绑定）</option>${opts}</select></div>
      <div class="form-item"><label>备注</label><input type="text" id="ewRemark" value="${escapeHtml(w.remark)}"></div>
    `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
        <button class="btn" id="ewOk">保存</button>`);
    mask.querySelector('#ewOk').onclick = async () => {
      const body = {
        ip: mask.querySelector('#ewIP').value.trim(),
        remark: mask.querySelector('#ewRemark').value.trim(),
      };
      const uid = mask.querySelector('#ewUser').value;
      if (uid) body.user_id = parseInt(uid, 10);
      else body.user_id = null;
      try {
        await API.put('/api/admin/whitelist/' + id, body);
        mask.remove();
        toast('已保存', 'ok');
        loadWhitelist();
      } catch (e) { toast(e.message, 'err'); }
    };
  });
}

function deleteWhitelist(id) {
  const mask = showModal('删除白名单条目', `<p>确定删除该IP白名单条目吗？绑定用户将无法通过该IP登录。</p>`,
    `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
     <button class="btn btn-danger" id="delWlOk">删除</button>`);
  mask.querySelector('#delWlOk').onclick = async () => {
    try {
      await API.del('/api/admin/whitelist/' + id);
      mask.remove();
      toast('已删除', 'ok');
      loadWhitelist();
    } catch (e) { toast(e.message, 'err'); }
  };
}

// ---------- IP段管理 ----------
async function loadSegments() {
  try {
    const list = (await API.get('/api/admin/segments')) || [];
    const tbody = document.querySelector('#segTable');
    tbody.innerHTML = list.map((s, i) => `
      <tr style="--i:${i}">
        <td>${s.id}</td>
        <td><code>${escapeHtml(s.cidr)}</code></td>
        <td>${escapeHtml(s.note)}</td>
        <td>${escapeHtml(s.created_at)}</td>
        <td><button class="btn btn-sm btn-danger" onclick="deleteSegment(${s.id})">删除</button></td>
      </tr>`).join('') || '<tr><td colspan="5" style="text-align:center;color:var(--muted)">暂无网段（仅 127.0.0.1 本机可访问登录/注册页）</td></tr>';
  } catch (e) { toast(e.message, 'err'); }
}

async function addSegment() {
  const cidr = document.querySelector('#segCIDR').value.trim();
  const note = document.querySelector('#segNote').value.trim();
  if (!cidr) { toast('请填写网段', 'err'); return; }
  try {
    await API.post('/api/admin/segments', { cidr, note });
    document.querySelector('#segCIDR').value = '';
    document.querySelector('#segNote').value = '';
    toast('已添加，立即生效', 'ok');
    loadSegments();
  } catch (e) { toast(e.message, 'err'); }
}

function deleteSegment(id) {
  const mask = showModal('删除访问网段', `<p>确定删除该网段吗？删除后，该网段内的 IP 将无法访问登录/注册页。\n<b>127.0.0.1（本机）不受影响，仍可访问。</b></p>`,
    `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
     <button class="btn btn-danger" id="delSegOk">删除</button>`);
  mask.querySelector('#delSegOk').onclick = async () => {
    try {
      await API.del('/api/admin/segments/' + id);
      mask.remove();
      toast('已删除，立即生效', 'ok');
      loadSegments();
    } catch (e) { toast(e.message, 'err'); }
  };
}

// ---------- IP段教程弹窗 ----------
function showSegmentTutorial() {
  const body = `
    <div style="line-height:1.7">
      <p style="font-weight:600;margin:0 0 4px">① IP 段用 CIDR 格式书写：<code>网络地址/掩码长度</code></p>
      <p style="margin:0 0 4px">例如 <code>192.168.1.0/24</code> 表示放行 <code>192.168.1.1 ~ 192.168.1.254</code> 的全部 IP。</p>
      <hr style="border:none;border-top:1px solid var(--border);margin:10px 0">
      <p style="font-weight:600;margin:0 0 4px">② 只放行单个 IP</p>
      <p style="margin:0 0 4px">直接填写对方 IP 即可，如 <code>192.168.1.5</code>（系统自动补成 <code>/32</code>），或者写 <code>192.168.1.5/32</code>。</p>
      <hr style="border:none;border-top:1px solid var(--border);margin:10px 0">
      <p style="font-weight:600;margin:0 0 4px">③ 常用掩码速查（IPv4）</p>
      <table class="tbl" style="width:100%;margin:0 0 8px">
        <thead><tr><th>写法</th><th>覆盖范围</th><th>适用场景</th></tr></thead>
        <tbody>
          <tr><td><code>10.0.0.0/8</code></td><td>10.0.0.0 ~ 10.255.255.255</td><td>大内网段</td></tr>
          <tr><td><code>172.16.0.0/12</code></td><td>172.16.0.0 ~ 172.31.255.255</td><td>常见私网段</td></tr>
          <tr><td><code>192.168.1.0/24</code></td><td>192.168.1.1 ~ 192.168.1.254</td><td>同网段办公区</td></tr>
          <tr><td><code>192.168.1.5/32</code></td><td>仅 192.168.1.5</td><td>单个 IP</td></tr>
        </tbody>
      </table>
      <hr style="border:none;border-top:1px solid var(--border);margin:10px 0">
      <p style="font-weight:600;margin:0 0 4px">④ 注意事项</p>
      <ul style="margin:0;padding-left:18px">
        <li>找不准网段时，<b>直接用对方 IP 写单条</b>最稳妥（自动 /32）。</li>
        <li>掩码越短范围越大；不确定前可先只加个别 IP 验证。</li>
        <li><b>127.0.0.1（本机）始终放行</b>，无需添加，也不会被删掉影响。</li>
        <li>添加/删除<b>立即生效</b>，无需重启服务器。</li>
      </ul>
    </div>`;
  showModal('添加 IP 段教程', body, `<button class="btn" onclick="this.closest('.modal-mask').remove()">知道了</button>`);
}

// ---------- 用户管理 ----------
async function loadUsers() {
  try {
    allUsers = (await API.get('/api/admin/users')) || [];
    const tbody = document.querySelector('#userTable');
    tbody.innerHTML = allUsers.map((u, i) => `
      <tr style="--i:${i}">
        <td>${u.id}</td>
        <td>${escapeHtml(u.username)}</td>
        <td>${escapeHtml(u.real_name)}</td>
        <td>${u.role === 'admin' ? '<span class="badge-on">管理员</span>' : '<span class="badge-off">普通用户</span>'}</td>
        <td>${escapeHtml(u.created_at)}</td>
        <td>
          <button class="btn btn-sm btn-outline" onclick="editUserName(${u.id})">修改姓名</button>
          ${u.role !== 'admin' ? `<button class="btn btn-sm" style="background:#8e44ad" onclick="transferAdmin(${u.id})">转交管理员权限</button>` : ''}
        </td>
      </tr>`).join('');
  } catch (e) { toast(e.message, 'err'); }
}

function editUserName(id) {
  const u = allUsers.find(x => x.id === id);
  if (!u) return;
  const mask = showModal('修改用户姓名', `
    <div class="form-item"><label>用户</label><div>${escapeHtml(u.username)}</div></div>
    <div class="form-item"><label>真实姓名</label><input type="text" id="euName" value="${escapeHtml(u.real_name)}"></div>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn" id="euOk">保存</button>`);
  mask.querySelector('#euOk').onclick = async () => {
    try {
      await API.put('/api/admin/users/' + id, { real_name: mask.querySelector('#euName').value.trim() });
      mask.remove();
      toast('已保存', 'ok');
      loadUsers();
    } catch (e) { toast(e.message, 'err'); }
  };
}

function transferAdmin(id) {
  const u = allUsers.find(x => x.id === id);
  if (!u) return;
  const mask = showModal('转交管理员权限', `
    <p>将管理员权限转交给 <b>${escapeHtml(u.real_name)}（${escapeHtml(u.username)}）</b>。</p>
    <p style="margin-top:8px;color:var(--danger)">转交后，<b>您将失去管理员权限，降为普通用户</b>，无法再访问本后台。请确认您已准备好交接。</p>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn btn-danger" id="trOk">确认转交</button>`);
  mask.querySelector('#trOk').onclick = async () => {
    try {
      const data = await API.post('/api/admin/transfer-admin', { user_id: id });
      mask.remove();
      toast(data.message, 'ok');
      setTimeout(() => { location.href = '/static/main.html'; }, 800);
    } catch (e) { toast(e.message, 'err'); }
  };
}

// ---------- 来文单位 ----------
async function loadUnits() {
  try {
    const units = (await API.get('/api/admin/units')) || [];
    const tbody = document.querySelector('#unitTable');
    tbody.innerHTML = units.map((u, i) => `
      <tr style="--i:${i}">
        <td>${u.id}</td>
        <td>${escapeHtml(u.name)}</td>
        <td>${escapeHtml(u.created_at)}</td>
        <td>
          <button class="btn btn-sm btn-outline" onclick="editUnit(${u.id})">编辑</button>
          <button class="btn btn-sm btn-danger" onclick="deleteUnit(${u.id})">删除</button>
        </td>
      </tr>`).join('') || '<tr><td colspan="4" style="text-align:center;color:var(--muted)">暂无单位，可在登记文件时自动添加</td></tr>';
  } catch (e) { toast(e.message, 'err'); }
}

async function addUnit() {
  const name = document.querySelector('#unitName').value.trim();
  if (!name) { toast('请输入单位名称', 'err'); return; }
  try {
    await API.post('/api/admin/units', { name });
    document.querySelector('#unitName').value = '';
    toast('已添加', 'ok');
    loadUnits();
    fillUnitOptions();
  } catch (e) { toast(e.message, 'err'); }
}

function editUnit(id) {
  API.get('/api/admin/units').then(units => {
    const u = units.find(x => x.id === id);
    if (!u) return;
    const mask = showModal('编辑单位名称', `
      <div class="form-item"><label>单位名称</label><input type="text" id="euName2" value="${escapeHtml(u.name)}"></div>
    `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
        <button class="btn" id="euOk2">保存</button>`);
    mask.querySelector('#euOk2').onclick = async () => {
      try {
        await API.put('/api/admin/units/' + id, { name: mask.querySelector('#euName2').value.trim() });
        mask.remove();
        toast('已保存', 'ok');
        loadUnits();
        fillUnitOptions();
      } catch (e) { toast(e.message, 'err'); }
    };
  });
}

function deleteUnit(id) {
  const mask = showModal('删除单位', `<p>确定删除该来文单位吗？已登记的文件不受影响。</p>`,
    `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
     <button class="btn btn-danger" id="delUnitOk">删除</button>`);
  mask.querySelector('#delUnitOk').onclick = async () => {
    try {
      await API.del('/api/admin/units/' + id);
      mask.remove();
      toast('已删除', 'ok');
      loadUnits();
      fillUnitOptions();
    } catch (e) { toast(e.message, 'err'); }
  };
}

// ---------- 归档记录 ----------
async function loadArchives() {
  try {
    const list = (await API.get('/api/admin/archives')) || [];
    const tbody = document.querySelector('#archiveTable');
    tbody.innerHTML = list.map((a, i) => `
      <tr style="--i:${i}">
        <td>${escapeHtml(a.archive.archive_no)}</td>
        <td>${escapeHtml(a.actor)}</td>
        <td>${a.archive.status === '已移交' ? '<span class="badge-on">已移交</span>' : a.archive.status === '已撤销' ? '<span class="badge-off">已撤销</span>' : '<span class="badge-warn">待移交</span>'}</td>
        <td>${escapeHtml(a.archive.created_at)}</td>
        <td>${a.archive.completed_at ? escapeHtml(a.archive.completed_at) : '<span style="color:var(--muted)">—</span>'}</td>
        <td>
          <button class="btn btn-sm btn-outline" onclick="printArchive(${a.archive.id})">查看/打印手续</button>
          ${a.archive.status === '待移交' ? `<button class="btn btn-sm btn-danger" onclick="revokeArchive(${a.archive.id})">撤销归档</button>` : ''}
          ${a.archive.status === '待移交' ? `<button class="btn btn-sm btn-success" onclick="completeArchive(${a.archive.id})">标记已移交</button>` : ''}
        </td>
      </tr>`).join('') || '<tr><td colspan="6" style="text-align:center;color:var(--muted)">暂无归档记录</td></tr>';
  } catch (e) { toast(e.message, 'err'); }
}

function printArchive(id) {
  window.open('/static/print_archive.html?id=' + id, '_blank');
}

function completeArchive(id) {
  const mask = showModal('标记已移交', `<p>请认真检查确认，一旦确认移交，该流程将无法回退。</p>`,
    `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
     <button class="btn btn-success" id="caOk">确认已移交</button>`);
  mask.querySelector('#caOk').onclick = async () => {
    try {
      await API.post('/api/admin/archives/' + id + '/complete', {});
      mask.remove();
      toast('已标记为已移交', 'ok');
      loadArchives();
    } catch (e) { toast(e.message, 'err'); }
  };
}

function revokeArchive(id) {
  const mask = showModal('撤销归档', `<p>确认撤销该归档移交单？<br>撤销后相关文件将<strong>回退到归档前的流转状态</strong>，可重新整理后再次归档。</p>`,
    `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
     <button class="btn btn-danger" id="rvOk">确认撤销</button>`);
  mask.querySelector('#rvOk').onclick = async () => {
    try {
      await API.post('/api/admin/archives/' + id + '/revoke', {});
      mask.remove();
      toast('已撤销归档，文件已回退', 'ok');
      loadArchives();
      loadFlow();
    } catch (e) { toast(e.message, 'err'); }
  };
}

// ---------- 审计记录 ----------
async function loadAudit() {
  try {
    const list = (await API.get('/api/admin/audit')) || [];
    const tbody = document.querySelector('#auditTable');
    const actionName = {
      register: '注册', register_doc: '登记文件', whitelist_mode: '白名单模式',
      whitelist_add: '白名单-添加', whitelist_update: '白名单-修改', whitelist_delete: '白名单-删除',
      user_update: '用户-修改', transfer_admin: '转交管理员', unit_add: '单位-添加',
      unit_update: '单位-修改', unit_delete: '单位-删除', archive: '归档', archive_complete: '归档-移交', archive_revoke: '撤销归档',
    };
    tbody.innerHTML = list.map((a, i) => `
      <tr style="--i:${i}">
        <td>${escapeHtml(a.log.created_at)}</td>
        <td>${escapeHtml(a.actor)}</td>
        <td>${escapeHtml(actionName[a.log.action] || a.log.action)}</td>
        <td>${escapeHtml(a.log.target_desc)}</td>
        <td>${escapeHtml(a.log.ip)}</td>
      </tr>`).join('') || '<tr><td colspan="5" style="text-align:center;color:var(--muted)">暂无审计记录</td></tr>';
  } catch (e) { toast(e.message, 'err'); }
}

// ---------- 搜索 ----------
document.querySelector('#flowSearch').addEventListener('input', debounce(() => {
  buildFlowList(document.querySelector('#flowSearch').value);
}));
document.querySelector('#adminTodoSearch').addEventListener('input', debounce(() => {
  loadAdminTodos(document.querySelector('#adminTodoSearch').value);
}));
document.querySelector('#adminMineSearch').addEventListener('input', debounce(() => {
  loadAdminMine(document.querySelector('#adminMineSearch').value);
}));
document.querySelector('#adminHistorySearch').addEventListener('input', debounce(() => {
  loadAdminMyHistory(document.querySelector('#adminHistorySearch').value);
}));
document.querySelector('#othersSearch').addEventListener('input', debounce(renderOthers));
document.querySelector('#othersUserSel').addEventListener('change', renderOthers);

// ---------- init ----------
(async () => {
  try {
    ME = await fetchMe();
    if (!ME || ME.role !== 'admin') {
      location.href = '/static/main.html';
      return;
    }
    renderTopbar(ME);
    fillClassOptions();
    defaultRegForm();
    await Promise.all([
      fillUnitOptions(),
      loadWhitelistMode(),
      loadWhitelist(),
      loadSegments(),
      loadUsers(),
      loadUnits(),
      loadArchives(),
      loadAudit(),
      loadFlow(),
      loadAdminTodos(),
      loadAdminMine(),
      loadAdminMyHistory(),
    ]);
  } catch (e) {
    toast(e.message, 'err');
    setTimeout(() => { location.href = '/static/login.html'; }, 800);
  }
})();
