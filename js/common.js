// shared helpers: keeps the unread-notification count in sync on every page
var UNREAD_KEY = 'hallease_unread';

function getUnread() {
  try {
    var v = localStorage.getItem(UNREAD_KEY);
    return v === null ? 4 : parseInt(v, 10);
  } catch (e) { return 4; }
}

function setUnread(n) {
  try { localStorage.setItem(UNREAD_KEY, String(n)); } catch (e) {}
  updateBadges();
}

function updateBadges() {
  var n = getUnread();
  document.querySelectorAll('.sidebar .badge').forEach(function (b) {
    b.textContent = n;
    b.style.display = n > 0 ? '' : 'none';
  });
  document.querySelectorAll('.bell').forEach(function (b) {
    b.textContent = '🔔 ' + n;
  });
}

function esc(s) {
  var d = document.createElement('div');
  d.textContent = s;
  return d.innerHTML;
}

document.addEventListener('DOMContentLoaded', updateBadges);
