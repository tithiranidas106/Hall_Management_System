// =========================================================
// HallEase - shared layout + helpers (load AFTER js/data.js)
//
// Every page after login only needs:
//   <body data-role="student|provost|security|staff" data-page="file.html" data-title="Page title">
//   <aside class="sidebar" id="sidebar"></aside>
//   <div class="main"><header class="topbar" id="topbar"></header> ...content... </div>
// The sidebar and the top bar are drawn from here, so they are identical on every page.
// =========================================================

// ---------- icons (24px line icons, drawn in the current text colour) ----------
var ICONS = {
  home: '<path d="M3 11l9-8 9 8"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c0-4 4-6 8-6s8 2 8 6"/>',
  users: '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c0-3.5 3-5.5 6.5-5.5s6.5 2 6.5 5.5"/><path d="M16 4.6a3.5 3.5 0 0 1 0 6.8M18 14.8c2 .7 3.5 2.3 3.5 5.2"/>',
  chat: '<path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.4A8 8 0 1 1 21 12z"/>',
  megaphone: '<path d="M3 11v2a1 1 0 0 0 1 1h3l8 4V6L7 10H4a1 1 0 0 0-1 1z"/><path d="M18.5 9a4 4 0 0 1 0 6"/>',
  grad: '<path d="M2 9l10-5 10 5-10 5z"/><path d="M6 11.5V16c0 1.5 3 3 6 3s6-1.5 6-3v-4.5"/>',
  utensils: '<path d="M6 3v7a2 2 0 0 0 4 0V3M8 10v11"/><path d="M17 3c-2 2-3 5-3 8h3v10"/>',
  clipboard: '<rect x="5.5" y="4" width="13" height="17" rx="2"/><path d="M9 4h6v3H9zM9 12h6M9 16h4"/>',
  card: '<rect x="2.5" y="5" width="19" height="14" rx="2.5"/><path d="M2.5 10h19M6 15h4"/>',
  moon: '<path d="M20 14.5A8 8 0 0 1 9.5 4 8 8 0 1 0 20 14.5z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6L7 7M17 17l1.4 1.4M5.6 18.4L7 17M17 7l1.4-1.4"/>',
  sunrise: '<path d="M3 19h18M6.5 19a5.5 5.5 0 0 1 11 0M12 5v3M4.6 10.6l1.8 1.8M19.4 10.6l-1.8 1.8"/>',
  logout: '<path d="M9 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h4M16 8l4 4-4 4M20 12H9"/>',
  chart: '<path d="M5 20v-9M12 20V4M19 20v-6"/>',
  shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
  wrench: '<path d="M14 6a4 4 0 0 0 5 5l-9 9a2.1 2.1 0 0 1-3-3l9-9z"/>',
  list: '<path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="M20 20l-4-4"/>',
  bell: '<path d="M6 9a6 6 0 0 1 12 0c0 6 2 7 2 7H4s2-1 2-7"/><path d="M10 20a2 2 0 0 0 4 0"/>',
  check: '<circle cx="12" cy="12" r="9"/><path d="M8 12l3 3 5-6"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  calendar: '<rect x="3.5" y="5" width="17" height="15" rx="2"/><path d="M3.5 10h17M8 3v4M16 3v4"/>',
  camera: '<path d="M4 8h3l2-3h6l2 3h3v11H4z"/><circle cx="12" cy="13" r="3.5"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  thumb: '<path d="M7 11v9H4v-9zM7 11l4-7c1.5 0 2.5 1 2.5 2.5V9H19a2 2 0 0 1 2 2.4l-1.2 6A2 2 0 0 1 17.8 19H7"/>',
  heart: '<path d="M12 20s-7.5-4.6-7.5-10A4.3 4.3 0 0 1 12 7.5 4.3 4.3 0 0 1 19.5 10c0 5.4-7.5 10-7.5 10z"/>',
  tag: '<path d="M3 12V4h8l10 10-8 8z"/><path d="M7.5 8.5h.01"/>',
  image: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><circle cx="9" cy="10" r="1.6"/><path d="M4 18l5-4.5 4 3.5 3-2.5 4 3.5"/>'
};

function icon(name, size) {
  return '<svg class="svg" width="' + (size || 18) + '" height="' + (size || 18) + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
    'stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + (ICONS[name] || '') + '</svg>';
}

// emoji that older data / strings still contain -> icon name
var EMOJI_ICON = {
  '🏠': 'home', '👤': 'user', '👥': 'users', '💬': 'chat', '📢': 'megaphone', '🎓': 'grad', '🍽️': 'utensils', '🍽': 'utensils', '📝': 'clipboard',
  '💳': 'card', '🌙': 'moon', '☀️': 'sun', '🌅': 'sunrise', '🚪': 'logout', '📊': 'chart', '🛡️': 'shield', '🛠️': 'wrench', '👷': 'wrench',
  '📋': 'list', '🔍': 'search', '🔎': 'search', '🔔': 'bell', '✅': 'check', '⏰': 'clock', '📅': 'calendar', '📷': 'camera', '✏️': 'edit',
  '🔒': 'lock', 'ℹ️': 'info'
};

// fills <i data-i="name"> and any .ico that holds a single emoji with the matching svg
function paintIcons(root) {
  (root || document).querySelectorAll('.ico:not([data-p]), [data-i]:not([data-p])').forEach(function (el) {
    var name = el.dataset.i || EMOJI_ICON[el.textContent.trim()];
    el.dataset.p = '1';
    if (!name || !ICONS[name]) return;
    el.innerHTML = icon(name, el.classList.contains('ico') ? 20 : (parseInt(el.dataset.s, 10) || 18));
  });
}

// ---------- navigation per role ----------
var NAV = {
  student: [
    {
      label: 'Main', items: [
        ['dashboard.html', 'home', 'Dashboard'], ['profile.html', 'user', 'My Profile'],
        ['feed.html', 'chat', 'Community Feed'], ['notices.html', 'megaphone', 'Notice Board']]
    },
    {
      label: 'Services', items: [
        ['directory.html', 'grad', 'Directories'], ['dining.html', 'utensils', 'Dining'],
        ['complaints.html', 'clipboard', 'Complaint Box'], ['payments.html', 'card', 'Payments'],
        ['late-entry.html', 'moon', 'Late Entry'], ['notifications.html', 'bell', 'Notifications', true]]
    },
    { label: 'Account', items: [['index.html', 'logout', 'Logout']] }
  ],
  provost: [
    { label: 'Overview', items: [['admin-dashboard.html', 'chart', 'Admin Dashboard']] },
    {
      label: 'Manage', items: [
        ['admin-notices.html', 'megaphone', 'Notices'], ['admin-dining.html', 'utensils', 'Dining Menu'],
        ['admin-complaints.html', 'clipboard', 'Complaints'], ['admin-payments.html', 'card', 'Payments'], ['admin-payment-register.html', 'list', 'Student Payment Register'],
        ['admin-late-entry.html', 'moon', 'Late Entry Records'], ['admin-people.html', 'grad', 'Manage Hall Members']]
    },
    { label: 'Account', items: [['index.html', 'logout', 'Logout']] }
  ],
  security: [
    { label: 'Overview', items: [['security-dashboard.html', 'shield', 'Security Dashboard']] },
    {
      label: 'Gate', items: [
        ['security-late-entry.html', 'moon', 'Record Late Entry'], ['security-log.html', 'list', 'Late Entry Log'],
        ['security-students.html', 'grad', 'Student Search']]
    },
    { label: 'Account', items: [['index.html', 'logout', 'Logout']] }
  ],
  staff: [
    { label: 'Staff', items: [['staff.html', 'wrench', 'My Tasks & Directory']] },
    { label: 'Account', items: [['index.html', 'logout', 'Logout']] }
  ]
};

// who is logged in on each kind of page (demo data) + where the top-bar search goes
var USERS = {
  student: { name: 'Tithi', sub: 'Student · Room 214', search: 'directory.html', hint: 'Search students & staff' },
  provost: { name: 'Dr. Shamima Nasrin', sub: 'Provost', search: 'admin-people.html', hint: 'Search students & staff' },
  security: { name: 'Md. Jalal Uddin', sub: 'Security', search: 'security-students.html', hint: 'Search students' },
  staff: { name: 'Abdul Karim', sub: 'Staff · Electrician', search: 'staff.html', hint: 'Search staff' }
};


// ---------- login session (written by index.html after POST /api/login) ----------
// Account roles: student | provost | admin_dining | admin_payment | admin_maintenance | staff | security
// The page layout only knows 4 kinds of pages; every admin account uses the "provost" layout.
var ADMIN_ROLES = ['provost', 'admin_dining', 'admin_payment', 'admin_maintenance'];
var HOME_PAGE = {
  student: 'dashboard.html', provost: 'admin-dashboard.html', admin_dining: 'admin-dashboard.html',
  admin_payment: 'admin-dashboard.html', admin_maintenance: 'admin-dashboard.html',
  security: 'security-dashboard.html', staff: 'staff.html'
};
var ROLE_LABEL = {
  provost: 'Provost', admin_dining: 'Admin · Dining', admin_payment: 'Admin · Payments',
  admin_maintenance: 'Admin · Maintenance', security: 'Security', staff: 'Staff'
};
// admin pages -> accounts allowed to open them (provost: everything).
// Maintenance admin = notices + complaint box, dining admin = dining menu, payment admin = payments.
var ACCESS = {
  'admin-dashboard.html':  ADMIN_ROLES,
  'admin-notices.html':    ['provost', 'admin_maintenance'],
  'admin-complaints.html': ['provost', 'admin_maintenance'],
  'admin-dining.html':     ['provost', 'admin_dining'],
  'admin-payments.html':   ['provost', 'admin_payment'],
  'admin-payment-register.html': ['provost', 'admin_payment'],
  'admin-late-entry.html': ['provost'],
  'admin-people.html':     ['provost']
};

function getSession() {
  try {
    var token = sessionStorage.getItem('hallease_token');
    var user = JSON.parse(sessionStorage.getItem('hallease_user') || 'null');
    if (!token || !user) return null;
    var payload = JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')));
    if (payload.exp && payload.exp * 1000 < Date.now()) return null;     // token expired
    return user;
  } catch (e) { return null; }
}

function logout() {
  try { sessionStorage.removeItem('hallease_token'); sessionStorage.removeItem('hallease_user'); } catch (e) {}
}

var API_BASE = 'http://localhost:8080';

// fetch() to the Go API with the login token. A 401 means the session is over (expired token,
// password changed on another device, deleted account): log out and go to the login page.
function authFetch(path, options) {
  options = options || {};
  options.headers = Object.assign({}, options.headers, { Authorization: 'Bearer ' + (sessionStorage.getItem('hallease_token') || '') });
  return fetch(API_BASE + path, options).then(function (r) {
    if (r.status === 401) { logout(); location.replace('index.html'); }
    return r;
  });
}

// ---------- Community + notification APIs (PostgreSQL-backed) ----------
function communityApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string' && !(options.body instanceof FormData)) {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api/community' + (path || ''), options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (d) {
      if (!r.ok) throw new Error(d.error || 'Community request failed.');
      return d;
    });
  });
}
function notificationApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string') {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api/notifications' + (path || ''), options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (d) {
      if (!r.ok) throw new Error(d.error || 'Notification request failed.');
      return d;
    });
  });
}

function paymentApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string') {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api' + (path || ''), options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (d) {
      if (!r.ok) throw new Error(d.error || 'Payment request failed.');
      return d;
    });
  });
}

function lateEntryApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string') {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api' + (path || ''), options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (d) {
      if (!r.ok) throw new Error(d.error || 'Late-entry request failed.');
      return d;
    });
  });
}
function refreshServerUnreadBadge() {
  if (!ACCOUNT || BLOCKED || ACCOUNT.role !== 'student') return Promise.resolve();
  return notificationApi('/unread-count').then(function (d) {
    document.querySelectorAll('.sidebar .badge, .bell .count').forEach(function (el) {
      el.textContent = d.unread_count || 0;
      el.style.display = d.unread_count > 0 ? '' : 'none';
      el.hidden = !(d.unread_count > 0);
    });
    document.querySelectorAll('.bell').forEach(function (b) {
      b.setAttribute('aria-label', (d.unread_count || 0) + ' unread notifications');
    });
  }).catch(function () {});
}

// ---------- notice board API ----------
// Calls /api/notices with the login token. Resolves with the parsed JSON body; rejects with an
// Error whose message is safe to show to the person (server message, or a generic one).
// 401 is already handled by authFetch (log out + login page).
function noticeApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string') {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api/notices' + (path || ''), options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (data) {
      if (r.ok) return data;
      var msg = data && data.error;
      if (r.status === 401) msg = 'Your session has expired. Please log in again.';
      else if (r.status === 403) msg = 'You do not have permission to do that.';
      throw new Error(msg || 'Something went wrong (error ' + r.status + '). Please try again.');
    });
  }, function () {
    throw new Error('Could not reach the server. Check your connection and try again.');
  });
}

// ---------- complaint box API ----------
// Same idea as noticeApi, for the complaint endpoints. `path` starts after /api, for example
//   complaintApi('/complaints/my')                      (student: own complaints)
//   complaintApi('/complaints', {method:'POST', body:{...}})
//   complaintApi('/admin/complaints')                   (Provost / Maintenance Admin: all complaints)
//   complaintApi('/admin/complaints/5', {method:'PUT', body:{status:'Open', response:'...'}})
// Resolves with the parsed JSON body; rejects with an Error whose message is safe to show.
function complaintApi(path, options) {
  options = options || {};
  if (options.body && typeof options.body !== 'string') {
    options.body = JSON.stringify(options.body);
    options.headers = Object.assign({ 'Content-Type': 'application/json' }, options.headers);
  }
  return authFetch('/api' + path, options).then(function (r) {
    return r.json().catch(function () { return {}; }).then(function (data) {
      if (r.ok) return data;
      var msg = data && data.error;
      if (r.status === 401) msg = 'Your session has expired. Please log in again.';
      else if (r.status === 403) msg = 'You do not have permission to do that.';
      throw new Error(msg || 'Something went wrong (error ' + r.status + '). Please try again.');
    });
  }, function () {
    throw new Error('Could not reach the server. Check your connection and try again.');
  });
}

// "2026-10-15T08:30:00Z" -> local calendar date as YYYY-MM-DD (for fmtDate)
function isoDay(ts) {
  var d = new Date(ts);
  return d.getFullYear() + '-' + ('0' + (d.getMonth() + 1)).slice(-2) + '-' + ('0' + d.getDate()).slice(-2);
}
function noticeIsNew(ts) { return Date.now() - new Date(ts).getTime() <= 10 * 86400000; }

// the student's profile picture lives in PostgreSQL/uploads: fetch it with the token (an <img>
// tag cannot send the Authorization header) and hand back a blob URL, or null when there is none.
function loadStudentPicture() {
  return authFetch('/api/student/profile/picture')
    .then(function (r) { return r.ok ? r.blob() : null; })
    .then(function (b) { return b ? URL.createObjectURL(b) : null; })
    .catch(function () { return null; });
}

function setTopbarAvatar(url) {
  var a = document.querySelector('.topbar .avatar');
  if (!a) return;
  a.innerHTML = url ? '<img src="' + url + '" alt="">' : esc(initials(USERS.student.name));
}
var ACCOUNT = getSession();
function canOpen(page) { return !!ACCOUNT && (!ACCESS[page] || ACCESS[page].indexOf(ACCOUNT.role) !== -1); }

// stop people from opening pages that are not theirs (not logged in, wrong role, or an admin area they do not manage)
var BLOCKED = false;
(function () {
  var role = document.body.dataset.role;
  if (!role) return;
  var page = document.body.dataset.page || location.pathname.split('/').pop();
  var dest = null;
  if (!ACCOUNT) dest = 'index.html';
  else if ((ADMIN_ROLES.indexOf(ACCOUNT.role) !== -1 ? 'provost' : ACCOUNT.role) !== role) dest = HOME_PAGE[ACCOUNT.role] || 'index.html';
  else if (!canOpen(page)) dest = HOME_PAGE[ACCOUNT.role];
  if (dest) {
    BLOCKED = true;
    document.documentElement.style.visibility = 'hidden';
    location.replace(dest);
  }
})();

// The role in sessionStorage is only a hint for the page layout; the server decides.
// Ask GET /api/me who this token really belongs to: an expired/invalid token logs out,
// a changed role moves the user to the right place. A server that is down is ignored.
if (ACCOUNT && !BLOCKED && document.body.dataset.role && window.fetch) {
  fetch(API_BASE + '/api/me', { headers: { Authorization: 'Bearer ' + sessionStorage.getItem('hallease_token') } })
    .then(function (r) {
      if (r.status === 401) { logout(); location.replace('index.html'); return null; }
      return r.ok ? r.json() : null;
    })
    .then(function (d) {
      if (!d || !d.user) return;
      sessionStorage.setItem('hallease_user', JSON.stringify(d.user));
      if (d.user.role !== ACCOUNT.role) location.replace(HOME_PAGE[d.user.role] || 'index.html');
    })
    .catch(function () {});
}

// who is logged in: replaces the demo names with the real account
if (ACCOUNT && !BLOCKED) {
  if (ACCOUNT.role === 'student') {
    ME.reg = ACCOUNT.registration_number; ME.name = ACCOUNT.name; ME.room = ACCOUNT.room_number || '';
    USERS.student.name = ACCOUNT.name;
    USERS.student.sub = 'Student' + (ME.room ? ' · Room ' + ME.room : '');
  } else if (ACCOUNT.role === 'staff') {
    STAFF_ME = ACCOUNT.name;
    var me = STAFF.filter(function (s) { return s.name === ACCOUNT.name; })[0];
    USERS.staff.name = ACCOUNT.name;
    USERS.staff.sub = 'Staff' + (me ? ' · ' + me.role : '');
  } else if (ACCOUNT.role === 'security') {
    USERS.security.name = ACCOUNT.name;
  } else {
    USERS.provost.name = ACCOUNT.name;
    USERS.provost.sub = ROLE_LABEL[ACCOUNT.role] || 'Admin';
    // search box only leads to pages this admin may open
    if (!canOpen('admin-people.html')) { USERS.provost.search = HOME_PAGE[ACCOUNT.role]; USERS.provost.hint = 'Search'; }
  }
}

// ---------- tiny helpers ----------
function esc(s) {
  return String(s === undefined || s === null ? '' : s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function initials(name) {
  var w = name.replace(/^(Dr\.|Md\.)\s*/, '').split(/\s+/).filter(Boolean);
  return (w.length > 1 ? w[0].charAt(0) + w[1].charAt(0) : w[0].charAt(0)).toUpperCase();
}

function greeting() {
  var h = new Date().getHours();
  return h < 12 ? 'Good morning' : h < 17 ? 'Good afternoon' : 'Good evening';
}

function longDate() {
  return new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
}

function toast(msg) {
  var t = document.createElement('div');
  t.className = 'toast';
  t.setAttribute('role', 'status');
  t.textContent = msg;
  document.body.appendChild(t);
  setTimeout(function () { t.remove(); }, 2400);
}

// category colour used on notices
var CAT_COLOR = { Payment: '#b8892b', Maintenance: '#5b6b8c', Event: '#2f8f5b', Dining: '#c4572f', General: '#2347c8' };
function catColor(c) { return CAT_COLOR[c] || CAT_COLOR.General; }

// complaint status: Pending -> Open -> Resolved
var STATUS_STEPS = ['Pending', 'Open', 'Resolved'];
// "pending", " OPEN " and "Open" are the same status: returns the canonical spelling (or the trimmed text if unknown)
function normStatus(s) {
  var t = String(s == null ? '' : s).trim(), low = t.toLowerCase();
  for (var i = 0; i < STATUS_STEPS.length; i++) if (STATUS_STEPS[i].toLowerCase() === low) return STATUS_STEPS[i];
  return t;
}
function statusClass(s) { s = normStatus(s); return s === 'Resolved' ? 'ok' : s === 'Open' ? 'info' : 'warn'; }
function statusTag(s) { return '<span class="tag ' + statusClass(s) + '">' + esc(normStatus(s)) + '</span>'; }
function tracker(status) {
  status = normStatus(status);
  var at = Math.max(0, STATUS_STEPS.indexOf(status));
  return '<ol class="track" aria-label="Status: ' + esc(status) + '">' + STATUS_STEPS.map(function (s, i) {
    return '<li class="' + (i < at ? 'done' : i === at ? 'now' : '') + '">' + s + '</li>';
  }).join('') + '</ol>';
}

// reads an image file, shrinks it (so it fits in localStorage) and gives back a data URL
function readImage(file, maxDim, cb) {
  if (!file || !/^image\//.test(file.type)) { cb(null, 'Please choose an image file.'); return; }
  var r = new FileReader();
  r.onload = function () {
    var img = new Image();
    img.onload = function () {
      var s = Math.min(1, maxDim / Math.max(img.width, img.height));
      var c = document.createElement('canvas');
      c.width = Math.round(img.width * s);
      c.height = Math.round(img.height * s);
      var ctx = c.getContext('2d');
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, c.width, c.height);
      ctx.drawImage(img, 0, 0, c.width, c.height);
      cb(c.toDataURL('image/jpeg', 0.8));
    };
    img.onerror = function () { cb(null, 'Could not read this image.'); };
    img.src = r.result;
  };
  r.readAsDataURL(file);
}

// ---------- notification counts ----------
function getUnread() {
  return load(NOTIFS_KEY, NOTIFS_SEED).filter(function (n) { return !n.read; }).length;
}
function setUnread() { updateBadges(); }   // kept so older code keeps working

// Number of complaints that are still "Pending", for the admin bell. It comes from PostgreSQL
// (GET /api/admin/complaints). Only admins who may open the complaint page ask for it.
// Call loadComplaintAlert() again after changing a complaint to refresh the bell.
var pendingComplaints = 0;
function loadComplaintAlert() {
  if (!ACCOUNT || BLOCKED || !canOpen('admin-complaints.html') || document.body.dataset.role !== 'provost') return Promise.resolve();
  return complaintApi('/admin/complaints').then(function (d) {
    pendingComplaints = (d.complaints || []).filter(function (c) { return normStatus(c.status) === 'Pending'; }).length;
    updateBadges();
  }).catch(function () {});   // the bell simply stays without this alert if the server cannot be reached
}

// Number of assigned complaints a staff member still has to finish (GET /api/staff/complaints/my).
var staffOpenTasks = 0;
function loadStaffTaskAlert() {
  if (!ACCOUNT || BLOCKED || ACCOUNT.role !== 'staff') return Promise.resolve();
  return complaintApi('/staff/complaints/my').then(function (d) {
    staffOpenTasks = (d.complaints || []).filter(function (c) { return normStatus(c.status) !== 'Resolved'; }).length;
    updateBadges();
  }).catch(function () {});
}

// Late-entry alerts are loaded from PostgreSQL, never from the old demo localStorage list.
var lateEntriesToday = 0;
function loadLateEntryAlert() {
  if (!ACCOUNT || BLOCKED) return Promise.resolve();
  var role = ACCOUNT.role, path = role === 'security' ? '/security/late-entries' :
    role === 'provost' ? '/admin/late-entries' : '';
  if (!path) return Promise.resolve();
  return lateEntryApi(path + '?date=' + encodeURIComponent(todayISO())).then(function (d) {
    lateEntriesToday = Number(d.today_count || 0);
    updateBadges();
  }).catch(function () {});
}

// small alert list for the bell of provost / security / staff
function getAlerts(role) {
  var out = [];
  var lateToday = lateEntriesToday;
  if (role === 'provost') {
    var un = pendingComplaints;   // real count from the server (0 until it arrives)
    if (un && canOpen('admin-complaints.html')) out.push({ n: un, href: 'admin-complaints.html', text: un + ' complaint' + (un > 1 ? 's' : '') + ' pending' });
    if (lateToday && canOpen('admin-late-entry.html')) out.push({ n: lateToday, href: 'admin-late-entry.html', text: lateToday + ' late entr' + (lateToday > 1 ? 'ies' : 'y') + ' today' });
  } else if (role === 'security') {
    // Security records are shown in the log/dashboard, not as alerts to the guard who created them.
  } else if (role === 'staff') {
    var open = staffOpenTasks;   // real count from the server (0 until it arrives)
    if (open) out.push({ n: open, href: 'staff.html', text: open + ' task' + (open > 1 ? 's' : '') + ' need your attention' });
  }
  return out;
}

function updateBadges() {
  var role = document.body.dataset.role, n = 0;
  if (role === 'student') {
    n = getUnread();
    refreshServerUnreadBadge();
  } else {
    var alerts = getAlerts(role), menu = document.getElementById('bellMenu');
    alerts.forEach(function (a) { n += a.n; });
    if (menu) {
      menu.innerHTML = '<h4>Alerts</h4>' + (alerts.map(function (a) {
        return '<a href="' + a.href + '">' + esc(a.text) + '</a>';
      }).join('') || '<div class="none">You are all caught up.</div>');
    }
  }
  document.querySelectorAll('.sidebar .badge').forEach(function (b) {
    b.textContent = n;
    b.style.display = n > 0 ? '' : 'none';
  });
  document.querySelectorAll('.bell').forEach(function (b) {
    b.innerHTML = icon('bell', 19) + '<span class="count" ' + (n ? '' : 'hidden') + '>' + n + '</span>';
    b.setAttribute('aria-label', n + ' unread alerts');
  });
}

// ---------- sidebar + top bar ----------
function renderLayout() {
  var role = document.body.dataset.role, side = document.getElementById('sidebar'), top = document.getElementById('topbar');
  if (!role || !NAV[role] || !side || !top) return;

  var page = document.body.dataset.page || location.pathname.split('/').pop() || 'index.html';
  var title = document.body.dataset.title || document.title.replace(/^HallEase\s*[-–]\s*/, '');
  var u = USERS[role];

  var html = '<div class="logo"><span class="mark">H</span><span>HallEase</span></div>';
  NAV[role].forEach(function (g) {
    // admin accounts only see the pages they manage
    var items = g.items.filter(function (it) { return !ACCOUNT || canOpen(it[0]); });
    if (!items.length) return;
    html += '<div class="nav-label">' + esc(g.label) + '</div>';
    items.forEach(function (it) {
      html += '<a href="' + it[0] + '"' + (it[0] === page ? ' class="active" aria-current="page"' : '') + '>' +
        icon(it[1], 18) + '<span>' + esc(it[2]) + '</span>' + (it[3] ? '<span class="badge">0</span>' : '') + '</a>';
    });
  });
  side.innerHTML = html;
  side.querySelectorAll('a[href="index.html"]').forEach(function (a) { a.addEventListener('click', logout); });

  var avatar = initials(u.name);

  var bell = role === 'student'
    ? '<a href="notifications.html" class="bell"></a>'
    : (role === 'security' || role === 'staff'
      ? '<button type="button" class="bell" id="bellBtn"></button><div class="dropdown" id="bellMenu" hidden></div>'
      : '');

  top.innerHTML =
    '<div class="top-left"><button type="button" class="menu-btn" id="menuBtn" aria-label="Open menu">' + icon('menu', 20) + '</button><h1>' + esc(title) + '</h1></div>' +
    '<div class="top-right">' +
    '<label class="top-search">' + icon('search', 16) + '<input type="search" placeholder="' + esc(u.hint) + '" aria-label="Search"></label>' +
    bell +
    '<div class="user"><div class="avatar">' + avatar + '</div>' +
    '<div><b>' + esc(u.name) + '</b><span class="muted">' + esc(u.sub) + '</span></div></div>' +
    '</div>';

  // mobile menu
  var overlay = document.createElement('div');
  overlay.className = 'overlay';
  document.body.appendChild(overlay);
  function closeMenu() { side.classList.remove('open'); overlay.classList.remove('show'); }
  document.getElementById('menuBtn').addEventListener('click', function () {
    side.classList.toggle('open'); overlay.classList.toggle('show');
  });
  overlay.addEventListener('click', closeMenu);

  // bell dropdown (provost / security / staff)
  var bellBtn = document.getElementById('bellBtn'), bellMenu = document.getElementById('bellMenu');
  if (bellBtn) {
    bellBtn.addEventListener('click', function (e) { e.stopPropagation(); bellMenu.hidden = !bellMenu.hidden; });
    document.addEventListener('click', function () { bellMenu.hidden = true; });
  }

  // top-bar search: Enter opens the page that has the search results
  var search = top.querySelector('.top-search input');
  search.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter') return;
    var q = search.value.trim();
    if (page === u.search) {
      var box = document.getElementById('q');
      if (box) { box.value = q; box.dispatchEvent(new Event('input')); }
    } else {
      location.href = u.search + '?q=' + encodeURIComponent(q);
    }
  });

  // arriving from the top-bar search: fill the page's own search box BEFORE the page draws its list
  var fromUrl = new URLSearchParams(location.search).get('q'), own = document.getElementById('q');
  if (fromUrl && own) { own.value = fromUrl; search.value = fromUrl; }

  updateBadges();
}

renderLayout();
loadComplaintAlert();
loadStaffTaskAlert();
loadLateEntryAlert();
if (ACCOUNT && !BLOCKED && ACCOUNT.role === 'student' && document.body.dataset.role === 'student' && document.body.dataset.page !== 'profile.html') {
  loadStudentPicture().then(function (url) { if (url) setTopbarAvatar(url); });
}

// anything marked data-access="page.html" is only shown to accounts that may open that page
document.querySelectorAll('[data-access]').forEach(function (el) {
  if (!canOpen(el.getAttribute('data-access'))) el.hidden = true;
});
document.querySelectorAll('.stat-strip, .grid').forEach(function (box) {
  if (box.children.length && !box.querySelector(':scope > :not([hidden])')) box.hidden = true;
});
paintIcons();
// pages draw lists with innerHTML after this file runs; paint the icons in whatever they add
new MutationObserver(function () { paintIcons(); }).observe(document.body, { childList: true, subtree: true });
