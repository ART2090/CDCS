// 登录页逻辑（账号 = 自动检测的IP，只读；用户仅输入姓名/密码）
'use strict';

let MY_IP = null;

async function loadMyIP() {
  try {
    const data = await API.get('/api/myip');
    MY_IP = data.ip;
    document.querySelector('#loginIP').value = MY_IP;
    document.querySelector('#regIP').value = MY_IP;
  } catch (e) {
    document.querySelector('#loginIP').value = '无法检测';
    document.querySelector('#regIP').value = '无法检测';
  }
}

function switchTab(name) {
  document.querySelector('#tabLogin').classList.toggle('active', name === 'login');
  document.querySelector('#tabReg').classList.toggle('active', name === 'reg');
  document.querySelector('#loginForm').style.display = name === 'login' ? '' : 'none';
  document.querySelector('#regForm').style.display = name === 'reg' ? '' : 'none';
  if (name === 'reg') loadModeTip();
}

async function loadModeTip() {
  try {
    const r = await fetch('/api/auth/me');
    const d = await r.json();
    const on = !!(d && d.data && d.data.whitelist_mode);
    document.querySelector('#regModeTip').textContent =
      'IP白名单严格模式' + (on ? '已开启（当前IP需在白名单且未被注册）' : '未开启（注册不限制IP）');
  } catch (_) {
    document.querySelector('#regModeTip').textContent = '';
  }
}

document.querySelector('#tabLogin').onclick = () => switchTab('login');
document.querySelector('#tabReg').onclick = () => switchTab('reg');

document.querySelector('#loginForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const password = document.querySelector('#loginPassword').value;
  if (!password) { toast('请输入密码', 'err'); return; }
  if (!MY_IP) { toast('IP检测失败，请刷新页面重试', 'err'); return; }
  const btn = e.target.querySelector('button');
  btn.disabled = true;
  try {
    const data = await API.post('/api/auth/login', { password });
    toast('登录成功', 'ok');
    setTimeout(() => {
      location.href = data.user.role === 'admin' ? '/static/admin.html' : '/static/main.html';
    }, 400);
  } catch (err) {
    toast(err.message, 'err');
    btn.disabled = false;
  }
});

document.querySelector('#regForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const realName = document.querySelector('#regRealName').value.trim();
  const password = document.querySelector('#regPassword').value;
  const password2 = document.querySelector('#regPassword2').value;
  if (!realName) { toast('请填写真实姓名', 'err'); return; }
  if (password !== password2) { toast('两次输入的密码不一致', 'err'); return; }
  if (!MY_IP) { toast('IP检测失败，请刷新页面重试', 'err'); return; }
  const btn = e.target.querySelector('button');
  btn.disabled = true;
  try {
    const data = await API.post('/api/auth/register', { real_name: realName, password });
    const msg = data.first_admin ? '注册成功，您是首个账号，已自动成为管理员，即将进入管理后台' : '注册成功，即将登录';
    toast(msg, 'ok');
    setTimeout(() => {
      location.href = data.first_admin ? '/static/admin.html' : '/static/main.html';
    }, 600);
  } catch (err) {
    toast(err.message, 'err');
    btn.disabled = false;
  }
});

// 已登录则直接跳转；否则检测IP
(async () => {
  try {
    const me = await fetchMe();
    location.href = me.role === 'admin' ? '/static/admin.html' : '/static/main.html';
  } catch (e) {
    loadMyIP();
  }
})();