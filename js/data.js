// =========================================================
// HallEase - shared sample data + small storage helpers.
// There is no backend yet, so everything is kept in localStorage.
// When the Go API is ready, replace the load()/save() calls with fetch().
// =========================================================

function load(key, seed) {
  try {
    var v = JSON.parse(localStorage.getItem(key));
    if (v !== null && v !== undefined) return v;
  } catch (e) {}
  return JSON.parse(JSON.stringify(seed));
}

function save(key, v) {
  try { localStorage.setItem(key, JSON.stringify(v)); return true; } catch (e) { return false; }
}

// ---------- small formatters ----------
function fmtDate(iso) {
  var p = iso.split('-'), m = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'];
  return parseInt(p[2], 10) + ' ' + m[parseInt(p[1], 10) - 1] + ' ' + p[0];
}
function fmtTime(t) {
  var h = parseInt(t.split(':')[0], 10), mi = t.split(':')[1];
  return (h % 12 || 12) + ':' + mi + ' ' + (h >= 12 ? 'PM' : 'AM');
}
function todayISO() {
  var d = new Date();
  return d.getFullYear() + '-' + ('0' + (d.getMonth() + 1)).slice(-2) + '-' + ('0' + d.getDate()).slice(-2);
}
function daysAgo(iso) {
  return Math.floor((new Date(todayISO()) - new Date(iso)) / 86400000);
}
function money(n) { return '৳ ' + Number(n).toLocaleString('en-US'); }

// ---------- people ----------
var ME = {reg: '2023331084', name: 'Tithi', room: '214'};   // the logged-in student (demo)

var STUDENTS = [
  {name:'Tithi', reg:'2023331084', dept:'CSE', room:'214', phone:'01712-345678'},
  {name:'Meghla Akter', reg:'2023331102', dept:'CSE', room:'216', phone:'01713-000102'},
  {name:'Nusrat Jahan', reg:'2022231045', dept:'EEE', room:'215', phone:'01714-000045'},
  {name:'Farzana Rahman', reg:'2022331019', dept:'BBA', room:'118', phone:'01715-000019'},
  {name:'Sadia Islam', reg:'2021231077', dept:'English', room:'120', phone:'01716-000077'},
  {name:'Mim Chowdhury', reg:'2023431008', dept:'Physics', room:'302', phone:'01717-000008'},
  {name:'Rumana Haque', reg:'2022131056', dept:'Mathematics', room:'305', phone:'01718-000056'},
  {name:'Anika Tabassum', reg:'2021331033', dept:'CSE', room:'210', phone:'01719-000033'}
];

var STAFF = [
  {name:'Abdul Karim', role:'Electrician', phone:'01811-222001', place:'Maintenance Room'},
  {name:'Jamal Mia', role:'Plumber', phone:'01811-222002', place:'Maintenance Room'},
  {name:'Salma Khatun', role:'Cleaner', phone:'01811-222003', place:'Ground Floor'},
  {name:'Rahim Sheikh', role:'Dining Manager', phone:'01811-222004', place:'Dining Hall'},
  {name:'Md. Jalal Uddin', role:'Security Guard (Night)', phone:'01811-000013', place:'Main Gate'}
];
var STAFF_ME = 'Abdul Karim';   // the logged-in staff member (demo)

// ---------- fees + payments ----------
var FEE = 6000;
var FEES_KEY = 'hallease_fees_v2';
var FEES_SEED = {'2023331084':3600,'2023331102':6000,'2022231045':6000,'2022331019':2000,'2021231077':6000,'2023431008':0,'2022131056':4500,'2021331033':6000};

var PREV_YEARS = [{year:2025, fee:4500, paid:4500}, {year:2024, fee:4500, paid:4500}];   // already settled
var PREV_PAID = PREV_YEARS.reduce(function (t, y) { return t + y.paid; }, 0);

var PAY_KEY = 'hallease_payments_v2';
// every amount in FEES_SEED has a matching receipt here, so records and totals always agree
var PAY_SEED = [
  {id:1, reg:'2023331084', amount:3600, iso:'2026-10-20', ref:'MR-20418'},
  {id:2, reg:'2021331033', amount:6000, iso:'2026-10-09', ref:'MR-20401'},
  {id:3, reg:'2022131056', amount:4500, iso:'2026-10-12', ref:'MR-20405'},
  {id:4, reg:'2021231077', amount:6000, iso:'2026-10-06', ref:'MR-20396'},
  {id:5, reg:'2022331019', amount:2000, iso:'2026-10-05', ref:'MR-20392'},
  {id:6, reg:'2022231045', amount:6000, iso:'2026-10-03', ref:'MR-20381'},
  {id:7, reg:'2023331102', amount:6000, iso:'2026-10-02', ref:'MR-20377'}
];

// admin data entry: add the amount to the student's paid total and keep the transaction
function recordPayment(reg, amount, iso, ref) {
  var fees = load(FEES_KEY, FEES_SEED);
  fees[reg] = (fees[reg] || 0) + amount;
  save(FEES_KEY, fees);
  var list = load(PAY_KEY, PAY_SEED);
  list.unshift({id: Date.now(), reg: reg, amount: amount, iso: iso, ref: ref});
  save(PAY_KEY, list);
}

// ---------- late entry ----------
var LATE_KEY = 'hallease_late';
var LATE_SEED = [
  {id:1, iso:'2026-10-14', time:'22:45', reg:'2023331084', name:'Tithi', room:'214', reason:'Library', by:'Md. Jalal Uddin'},
  {id:2, iso:'2026-10-06', time:'23:10', reg:'2023331084', name:'Tithi', room:'214', reason:'Family emergency', by:'Md. Jalal Uddin'},
  {id:3, iso:'2026-10-18', time:'22:20', reg:'2022231045', name:'Nusrat Jahan', room:'215', reason:'Lab work', by:'Md. Jalal Uddin'},
  {id:4, iso:'2026-10-19', time:'23:00', reg:'2021331033', name:'Anika Tabassum', room:'210', reason:'Project meeting', by:'Md. Jalal Uddin'}
];

// ---------- notices ----------
var NOTICES_KEY = 'hallease_notices_v2';
var NOTICES_SEED = [
  {id:1, title:'Hall Fee Deadline Extended', cat:'Payment', by:'Provost Office', iso:'2026-10-15', edited:false,
   body:'The last date for paying the hall fee for the Fall semester has been extended to 31 October 2026. Students are requested to clear their dues at the accounts office.'},
  {id:2, title:'Water Tank Cleaning on Sunday', cat:'Maintenance', by:'Hall Authority', iso:'2026-10-13', edited:false,
   body:'Water supply will remain off from 9 AM to 2 PM this Sunday for tank cleaning. Please store enough water in advance.'},
  {id:3, title:'Hall Cultural Night Registration', cat:'Event', by:'Provost Office', iso:'2026-10-10', edited:false,
   body:'Interested students can register their names for the Hall Cultural Night with the Cultural Secretary by 25 October.'},
  {id:4, title:'Dining Rules Updated', cat:'Dining', by:'Hall Authority', iso:'2026-10-02', edited:false,
   body:'Meal tokens must be collected before 8 PM for dinner. Guests need prior permission from the dining manager.'}
];
function getNotices() { return load(NOTICES_KEY, NOTICES_SEED); }
function saveNotices(v) { save(NOTICES_KEY, v); }

// ---------- dining ----------
var MENU_KEY = 'hallease_menu_v2';
var MENU_HIST_KEY = 'hallease_menu_hist_v2';
var MENU_ICON = {Breakfast:'<i data-i="sunrise"></i>', Lunch:'<i data-i="sun"></i>', Dinner:'<i data-i="moon"></i>'};
var MENU_SEED = {
  date: null,
  meals: {
    Breakfast: {time:'8:00 – 10:00', items:[{name:'Paratha (2 pcs)', price:20}, {name:'Egg Omelette', price:15}, {name:'Mixed Vegetables', price:10}, {name:'Tea', price:8}]},
    Lunch:     {time:'1:00 – 2:30',  items:[{name:'Rice', price:15}, {name:'Chicken Curry', price:50}, {name:'Dal', price:10}, {name:'Mixed Vegetable', price:12}]},
    Dinner:    {time:'8:00 – 9:30',  items:[{name:'Khichuri', price:30}, {name:'Beef Curry', price:60}, {name:'Egg Fry', price:15}, {name:'Salad', price:5}]}
  }
};
var MENU_HIST_SEED = [
  {iso:'2026-10-16', Breakfast:'Ruti, Dal, Egg',     Lunch:'Rice, Fish Curry',   Dinner:'Polao, Chicken Roast'},
  {iso:'2026-10-15', Breakfast:'Paratha, Bhaji',     Lunch:'Rice, Beef, Dal',    Dinner:'Rice, Fish, Vegetables'},
  {iso:'2026-10-14', Breakfast:'Khichuri, Egg',      Lunch:'Rice, Chicken',      Dinner:'Ruti, Beef, Dal'}
];
function getMenu() { return load(MENU_KEY, MENU_SEED); }
function getMenuHistory() {
  return load(MENU_HIST_KEY, MENU_HIST_SEED).sort(function (a, b) { return b.iso.localeCompare(a.iso); });
}
function mealSummary(meal) { return meal.items.map(function (i) { return i.name; }).join(', '); }

// Save today's menu. If a menu from an earlier day was saved before, it moves to "Previous Menus".
function saveMenu(menu) {
  var t = todayISO(), old = load(MENU_KEY, MENU_SEED);
  if (old.date && old.date !== t) {
    var hist = load(MENU_HIST_KEY, MENU_HIST_SEED);
    hist.unshift({iso: old.date,
      Breakfast: mealSummary(old.meals.Breakfast), Lunch: mealSummary(old.meals.Lunch), Dinner: mealSummary(old.meals.Dinner)});
    save(MENU_HIST_KEY, hist);
  }
  menu.date = t;
  save(MENU_KEY, menu);
}

// ---------- complaints ----------
// status: Pending -> Open -> Resolved. Only staff move it forward (Open / Mark Done). assignedTo is set by the provost.
var COMPLAINTS_KEY = 'hallease_complaints_v2';
var COMPLAINTS_SEED = [
  {id:110, cat:'Electricity', subject:'Fan not working in room 214', details:'The ceiling fan stopped working two days ago.', place:'Room 214', date:'12 Oct 2026', status:'Pending', student:'Tithi (Room 214)', assignedTo:'Abdul Karim'},
  {id:111, cat:'Water', subject:'Low water pressure on 2nd floor', details:'Water pressure is very low in the morning.', place:'2nd floor', date:'14 Oct 2026', status:'Open', student:'Tithi (Room 214)', assignedTo:'Jamal Mia'},
  {id:112, cat:'Cleanliness', subject:'Corridor not cleaned', details:'East wing corridor was not cleaned for 3 days.', place:'East wing corridor', date:'8 Oct 2026', status:'Resolved', student:'Tithi (Room 214)', assignedTo:'Salma Khatun'},
  {id:113, cat:'Electricity', subject:'Tube light flickering', details:'The tube light in the corridor keeps flickering at night.', place:'Corridor, 2nd floor', date:'15 Oct 2026', status:'Open', student:'Nusrat Jahan (Room 215)', assignedTo:'Abdul Karim'},
  {id:114, cat:'Electricity', subject:'Socket repair', details:'The wall socket near the study table is loose.', place:'Room 120', date:'19 Oct 2026', status:'Pending', student:'Sadia Islam (Room 120)', assignedTo:'Abdul Karim'},
  {id:115, cat:'Security', subject:'Main gate light not working', details:'The light at the main gate has been off since yesterday.', place:'Main gate', date:'20 Oct 2026', status:'Pending', student:'Anika Tabassum (Room 210)'},
  {id:116, cat:'Dining', subject:'Broken table in dining hall', details:'Two tables near the window are broken.', place:'Dining hall', date:'21 Oct 2026', status:'Pending', student:'Meghla Akter (Room 216)'}
];
function getComplaints() { return load(COMPLAINTS_KEY, COMPLAINTS_SEED); }
function saveComplaints(v) { save(COMPLAINTS_KEY, v); }
function isMine(c) { return !c.student || c.student.indexOf(ME.name) === 0; }

// ---------- notifications (student) ----------
var NOTIFS_KEY = 'hallease_notifs';
var NOTIFS_SEED = [
  {id:1, ico:'💳', text:'Payment due: Hall Fee ৳ 2,400 – last date 31 Oct 2026', time:'Today', read:false},
  {id:2, ico:'💬', text:'Nusrat commented on your post', time:'Today', read:false},
  {id:3, ico:'📢', text:'New notice: Water Tank Cleaning on Sunday', time:'13 Oct 2026', read:false},
  {id:4, ico:'📢', text:'New notice: Hall Fee Deadline Extended', time:'15 Oct 2026', read:false},
  {id:5, ico:'✅', text:'Complaint #112 resolved', time:'16 Oct 2026', read:true},
  {id:6, ico:'🍽️', text:'Dining rules updated', time:'2 Oct 2026', read:true}
];
// the provost / staff pages call this so the student really gets a notification
function pushNotif(ico, text) {
  var items = load(NOTIFS_KEY, NOTIFS_SEED);
  items.unshift({id: Date.now(), ico: ico, text: text, time: 'Just now', read: false});
  save(NOTIFS_KEY, items);
  if (typeof updateBadges === 'function') updateBadges();
}

// ---------- community feed ----------
// reacts: {studentName: emoji}  (one reaction per student)   comments: [{id, name, text, ts}]
var POSTS_KEY = 'hallease_posts_v2';
var POSTS_SEED = [
  {id:1, name:'Meghla Akter', type:'Buy & Sell', text:'Selling a study table in good condition. Contact room 216.', price:1800, img:null,
   ts: Date.now() - 2 * 3600 * 1000,
   reacts:{'Nusrat Jahan':'👍', 'Sadia Islam':'👍', 'Anika Tabassum':'❤️'},
   comments:[{id:1, name:'Nusrat Jahan', text:'Is it still available?', ts: Date.now() - 3600 * 1000}]},
  {id:2, name:'Tithi', type:'Lost & Found', text:'Lost a black umbrella near the dining hall. Please contact room 214 if you find it.', price:null, img:null,
   ts: Date.now() - 26 * 3600 * 1000,
   reacts:{'Meghla Akter':'👍'},
   comments:[{id:2, name:'Nusrat Jahan', text:'I saw one near the dining entrance yesterday.', ts: Date.now() - 20 * 3600 * 1000}]}
];
function getPosts() { return load(POSTS_KEY, POSTS_SEED); }
function savePosts(v) { return save(POSTS_KEY, v); }
function timeAgo(ts) {
  var m = Math.floor((Date.now() - ts) / 60000);
  if (m < 1) return 'Just now';
  if (m < 60) return m + ' min ago';
  var h = Math.floor(m / 60);
  if (h < 24) return h + (h === 1 ? ' hour ago' : ' hours ago');
  var d = Math.floor(h / 24);
  return d === 1 ? 'Yesterday' : d + ' days ago';
}
