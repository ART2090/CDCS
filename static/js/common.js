// 公共工具函数
'use strict';

const API = {
  async request(path, opts = {}) {
    const init = { method: opts.method || 'GET', headers: {} };
    if (opts.body !== undefined) {
      init.headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(opts.body);
    }
    let res;
    try {
      res = await fetch(path, init);
    } catch (e) {
      throw new Error('网络错误，无法连接服务器');
    }
    let data = null;
    try { data = await res.json(); } catch (e) { /* ignore */ }
    if (res.status === 401) {
      // 会话失效，跳回登录页
      if (!location.pathname.endsWith('login.html')) {
        location.href = '/static/login.html';
      }
      throw new Error((data && data.error) || '未登录');
    }
    if (!res.ok || !data || !data.ok) {
      throw new Error((data && data.error) || ('请求失败 (' + res.status + ')'));
    }
    return data.data;
  },

  get(path) { return this.request(path); },
  post(path, body) { return this.request(path, { method: 'POST', body }); },
  put(path, body) { return this.request(path, { method: 'PUT', body }); },
  del(path) { return this.request(path, { method: 'DELETE' }); },
};

let _me = null;
async function fetchMe(force = false) {
  if (_me && !force) return _me;
  const data = await API.get('/api/auth/me');
  _me = data.user;
  _me.whitelist_mode = data.whitelist_mode;
  return _me;
}

function toast(msg, type = '') {
  let t = document.querySelector('.toast');
  if (!t) {
    t = document.createElement('div');
    t.className = 'toast';
    document.body.appendChild(t);
  }
  t.textContent = msg;
  t.className = 'toast show ' + type;
  clearTimeout(t._timer);
  t._timer = setTimeout(() => { t.className = 'toast'; }, 2600);
}

function escapeHtml(s) {
  if (s === null || s === undefined) return '';
  return String(s).replace(/[&<>"']/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[c]));
}

function debounce(fn, ms = 250) {
  let t;
  return function (...args) {
    clearTimeout(t);
    t = setTimeout(() => fn.apply(this, args), ms);
  };
}

// ---------- modal ----------
function showModal(title, bodyHTML, footHTML = '') {
  const mask = document.createElement('div');
  mask.className = 'modal-mask show';
  mask.innerHTML = `
    <div class="modal">
      <div class="m-head"><span>${escapeHtml(title)}</span><span class="close-x">&times;</span></div>
      <div class="m-body">${bodyHTML}</div>
      ${footHTML ? `<div class="m-foot">${footHTML}</div>` : ''}
    </div>`;
  mask.querySelector('.close-x').onclick = () => mask.remove();
  mask.addEventListener('click', e => { if (e.target === mask) mask.remove(); });
  document.body.appendChild(mask);
  return mask;
}

function closeModal(mask) { if (mask) mask.remove(); }

// ---------- shared helpers ----------
function displayName(u) {
  if (!u) return '';
  return (u.real_name || u.username);
}

function formatUser(u) {
  if (!u) return '';
  return escapeHtml(u.real_name || u.username) + ' <span class="muted-s">(' + escapeHtml(u.username) + ')</span>';
}

// 密级样式
// years>0 时在密级后追加"x年"，如「秘密5年」；0 表示未选/不限，只显示「秘密」
function clsText(c, years) {
  const y = Number(years) || 0;
  return c + (y > 0 ? y + '年' : '');
}

function clsTag(c, years) {
  const danger = ['秘密', '机密', '绝密'];
  return `<span class="tag ${danger.includes(c) ? 'secret' : ''}">${escapeHtml(clsText(c, years))}</span>`;
}

function statusTag(status) {
  if (status === 'pending') return '<span class="tag secret">待接收</span>';
  if (status === 'accepted') return '<span class="tag holding">持有中</span>';
  if (status === 'archived') return '<span class="tag archived">已归档</span>';
  return '';
}

// 渲染文件登记信息行（管理员登记时输入的内容，供外层 .kv 网格使用）
function docInfoRows(doc) {
  if (!doc) return '';
  return `
      <div class="k" style="--i:1">文件标题</div><div class="v" style="--i:1">${escapeHtml(doc.title)}</div>
      <div class="k" style="--i:2">密&nbsp;&nbsp;&nbsp;&nbsp;级</div><div class="v" style="--i:2">${clsTag(doc.classification, doc.class_years)}</div>
      <div class="k" style="--i:3">密级年限</div><div class="v" style="--i:3">${escapeHtml(String(Number(doc.class_years) || 0) === '0' ? '未设置' : (Number(doc.class_years) + '年'))}</div>
      <div class="k" style="--i:4">收发文日期</div><div class="v" style="--i:4">${escapeHtml(doc.receive_date)}</div>
      <div class="k" style="--i:5">来文单位</div><div class="v" style="--i:5">${escapeHtml(doc.issuing_unit)}</div>
      <div class="k" style="--i:6">发文年份</div><div class="v" style="--i:6">${escapeHtml(doc.issue_year)}年</div>
      <div class="k" style="--i:7">发文序号</div><div class="v" style="--i:7">${escapeHtml(doc.issue_seq)}</div>
      <div class="k" style="--i:8">份数 / 份号</div><div class="v" style="--i:8">共${escapeHtml(String(doc.copies))}份 / 第${escapeHtml(String(doc.copy_no))}份</div>
      ${doc.notes ? `<div class="k" style="--i:9">备&nbsp;&nbsp;&nbsp;&nbsp;注</div><div class="v" style="--i:9">${escapeHtml(doc.notes)}</div>` : ''}`;
}

// 独立的详情信息块（自带 .kv 网格）
function docInfoHTML(doc) {
  if (!doc) return '<div class="empty">请选择文件查看详情</div>';
  return `<div class="kv">${docInfoRows(doc)}</div>`;
}

function docNoText(d) {
  return d.doc_no || ('〔' + d.issue_year + '〕' + d.issue_seq + '号');
}


// 渲染流转时间线
function timelineHTML(history) {
  if (!history || !history.length) return '<div class="empty">暂无流转记录</div>';
  const actionName = {
    register: '登记建档',
    transfer: '转交',
    receive: '接收',
    reject: '拒收',
    archive: '归档',
  };
  let html = '<ul class="timeline">';
  history.forEach((h, i) => {
    const t = h.transfer;
    const act = actionName[t.action] || t.action;
    const from = h.from_name ? escapeHtml(h.from_name) : '（系统/管理员）';
    let desc;
    if (t.action === 'receive') {
      desc = `<b>${escapeHtml(h.to_name)}</b> 接收了文件`;
    } else if (t.action === 'reject') {
      desc = `<b>${escapeHtml(h.from_name)}</b> 拒收该文件${t.remark ? '，拒收原因：' + escapeHtml(t.remark) : ''}`;
    } else if (t.action === 'archive') {
      desc = `<b>${escapeHtml(h.to_name || '管理员')}</b> 将文件归档${t.remark ? '（' + escapeHtml(t.remark) + '）' : ''}`;
    } else if (t.action === 'register') {
      desc = `<b>${escapeHtml(h.to_name)}</b> 登记建档`;
    } else {
      desc = `<b>${from}</b> 转交给 <b>${escapeHtml(h.to_name)}</b>`;
    }
    html += `<li class="${i === history.length - 1 ? 'new' : ''}" style="--i:${i}">
      <div class="time">${escapeHtml(t.created_at)} · ${escapeHtml(act)}</div>
      <div class="desc">${desc}</div>
    </li>`;
  });
  return html + '</ul>';
}

async function logout() {
  try {
    await API.post('/api/auth/logout');
  } catch (e) {
    // 即使请求失败也继续跳转到登录页
  }
  location.href = '/static/login.html';
}

// ---------- 年底归还/归档提醒（时间验证） ----------
// 持有天数：自最近一次 accepted 流水时间起算
function holdDays(holdSince, now) {
  if (!holdSince) return -1;
  const base = now ? new Date(now) : new Date();
  const start = new Date(holdSince.replace(' ', 'T'));
  if (isNaN(start.getTime())) return -1;
  return (base - start) / 86400000;
}

// 计算灯位：none / yellow / red
// holdSince  最近一次 accepted 流水时间（'YYYY-MM-DD HH:MM:SS'）
// selfIsAdmin 查看者自己是否为管理员（管理员本人持有不亮黄灯）
// now         可选注入时间（测试/演示用），默认当前时间
function holdLight(holdSince, selfIsAdmin, now) {
  const days = holdDays(holdSince, now);
  if (days < 0) return 'none';
  const base = now ? new Date(now) : new Date();
  const inYearEnd = (base.getMonth() + 1) >= 11; // 11月1日起进入年底窗口
  if (selfIsAdmin) {
    // 管理员本人持有的文件：不亮黄灯；到 11 月亮红灯，提醒整理归档
    return inYearEnd ? 'red' : 'none';
  }
  // 普通用户：超1个月（30天）亮黄灯；到 11 月仍未归还亮红灯
  if (inYearEnd) return 'red';
  return days > 30 ? 'yellow' : 'none';
}

function holdLightText(level, selfIsAdmin) {
  if (level === 'yellow') return '持有超过1个月，请归还管理员';
  if (level === 'red') return selfIsAdmin ? '已到年底，请整理归档' : '已到年底，请立即转回管理员统一归档';
  return '';
}

// 文件条目前的闪烁灯
function holdDotHTML(level, selfIsAdmin) {
  if (!level) return '';
  return `<span class="light-dot light-${level}" title="${escapeHtml(holdLightText(level, selfIsAdmin))}"></span>`;
}

// 文件条目末尾的文字角标
function holdTagHTML(level, selfIsAdmin) {
  if (!level) return '';
  return `<span class="remind-tag light-${level}">${escapeHtml(holdLightText(level, selfIsAdmin))}</span>`;
}

// 我的经手状态标签：基于我最近一次经手动作（而非文件的全局当前状态）。
// 转出=>已转交、拒收=>已拒收、接收/登记且仍在我手=>持有中、归档=>已归档。
function myHandledTag(touches) {
  const last = touches && touches.length ? touches[touches.length - 1] : null;
  const t = last && last.transfer ? last.transfer : last;
  if (!t) return '';
  switch (t.action) {
    case 'archive': return '<span class="tag archived">已归档</span>';
    case 'transfer': return '<span class="tag">已转交</span>';
    case 'reject': return '<span class="tag warn">已拒收</span>';
    case 'receive': return '<span class="tag holding">持有中</span>';
    case 'register': return '<span class="tag holding">持有中</span>';
    default: return '';
  }
}

// 顶部栏渲染
function renderTopbar(me, extra = '') {
  const badge = me.role === 'admin' ? '<span class="role-badge">管理员</span>' : '';
  const adminLink = me.role === 'admin'
    ? `<a href="/static/admin.html" class="btn btn-sm" style="float:none">管理后台</a>` : '';
  document.querySelector('#topbar').innerHTML = `
    <div class="brand">密级文件流转系统<small>Classified Document Circulation</small></div>
    <div class="right">
      ${extra}
      ${adminLink}
      <span class="user">${escapeHtml(me.real_name)}（${escapeHtml(me.username)}）${badge}</span>
      <button onclick="logout()">退出登录</button>
    </div>`;
}

// 选择用户的弹窗
function userSelectModal(title, users, excludeIds, onConfirm) {
  const opts = users
    .filter(u => !excludeIds || !excludeIds.includes(u.id))
    .map(u => `<option value="${u.id}">${escapeHtml(u.real_name)}（${escapeHtml(u.username)}）</option>`)
    .join('');
  if (!opts) {
    toast('暂无可选择的用户', 'err');
    return;
  }
  const mask = showModal(title, `
    <div class="form-item">
      <label>选择接收用户</label>
      <select id="targetUser">
        ${opts}
      </select>
    </div>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn" id="confirmBtn">确认发送</button>`);
  mask.querySelector('#confirmBtn').onclick = () => {
    const uid = parseInt(mask.querySelector('#targetUser').value, 10);
    onConfirm(uid);
    mask.remove();
  };
  return mask;
}

// 拒收并转交弹窗：需选择接收用户并填写拒收原因（必填）
function rejectTransferModal(users, excludeIds, onConfirm) {
  const opts = users
    .filter(u => !excludeIds || !excludeIds.includes(u.id))
    .map(u => `<option value="${u.id}">${escapeHtml(u.real_name)}（${escapeHtml(u.username)}）</option>`)
    .join('');
  if (!opts) {
    toast('暂无可选择的用户', 'err');
    return;
  }
  const mask = showModal('拒收并转交', `
    <div class="form-item">
      <label>选择接收用户</label>
      <select id="rejectTargetUser">
        ${opts}
      </select>
    </div>
    <div class="form-item">
      <label>拒收原因（必填，将记录在流转时间线上）</label>
      <textarea id="rejectReason" rows="3" placeholder="请说明具体拒收原因，如：该文件不属于本科室业务范围"></textarea>
    </div>
  `, `<button class="btn btn-outline" onclick="this.closest('.modal-mask').remove()">取消</button>
      <button class="btn btn-warn" id="rejectConfirmBtn">确认拒收并转交</button>`);
  mask.querySelector('#rejectConfirmBtn').onclick = () => {
    const reason = mask.querySelector('#rejectReason').value.trim();
    if (!reason) {
      toast('请填写拒收原因', 'err');
      return;
    }
    const uid = parseInt(mask.querySelector('#rejectTargetUser').value, 10);
    onConfirm(uid, reason);
    mask.remove();
  };
  return mask;
}

// 勾选状态管理
function updateSelectAllUI(sel) {
  if (!sel || !sel.selectAllBtn) return;
  const rows = sel.list ? sel.list.querySelectorAll('.list-item') : [];
  const selectable = Array.from(rows).filter(r => !sel.selectAllPred || sel.selectAllPred(r));
  const all = selectable.length > 0 && selectable.every(r => r.querySelector('input[type=checkbox]').checked);
  sel.selectAllBtn.textContent = all ? '取消全选' : '全选';
}

// 「全选 / 取消全选」：作用于当前可见（搜索过滤后）行；pred(row) 可限制参与的行（如跳过已归档）
function toggleSelectAll(sel, btn, pred) {
  if (!sel) return;
  if (btn) sel.selectAllBtn = btn;
  if (pred) sel.selectAllPred = pred;
  if (!sel.list) return;
  const rows = sel.list.querySelectorAll('.list-item');
  if (!rows.length) return;
  const cbs = Array.from(sel.list.querySelectorAll('.list-item input[type=checkbox]'));
  const selectable = Array.from(rows).filter(r => !sel.selectAllPred || sel.selectAllPred(r));
  if (!selectable.length) return;
  const all = selectable.every(r => r.querySelector('input[type=checkbox]').checked);
  selectable.forEach(row => {
    const cb = row.querySelector('input[type=checkbox]');
    const doc = sel.rowData.get(row);
    if (cb && doc) {
      cb.checked = !all;
      sel.toggle(row, doc);
    }
  });
}

function makeSelector() {
  return {
    ids: new Set(),
    list: null, // DOM list container
    rowData: new Map(), // itemEl -> doc
    toggle(itemEl, doc) {
      const cb = itemEl.querySelector('input[type=checkbox]');
      if (cb.checked) this.ids.add(doc.id); else this.ids.delete(doc.id);
      itemEl.classList.toggle('selected', cb.checked);
      this.syncBar();
      updateSelectAllUI(this);
    },
    clear() {
      this.ids.clear();
      if (this.list) this.list.querySelectorAll('input[type=checkbox]').forEach(c => c.checked = false);
      if (this.list) this.list.querySelectorAll('.list-item').forEach(el => el.classList.remove('selected'));
      this.syncBar();
      updateSelectAllUI(this);
    },
    idsArray() { return Array.from(this.ids); },
    syncBar() { /* overridden */ },
  };
}