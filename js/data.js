// shared sample data + tiny storage helpers (used by provost and security pages)
function load(key, seed) {
  try { var v = JSON.parse(localStorage.getItem(key)); if (v) return v; } catch (e) {}
  return seed;
}
function save(key, v) { try { localStorage.setItem(key, JSON.stringify(v)); } catch (e) {} }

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
  {name:'Abdul Karim', role:'Dining Manager', phone:'01811-000011', place:'Dining Hall'},
  {name:'Salma Begum', role:'Housekeeping Supervisor', phone:'01811-000012', place:'Ground Floor'},
  {name:'Md. Jalal Uddin', role:'Security Guard (Night)', phone:'01811-000013', place:'Main Gate'},
  {name:'Rafiq Mia', role:'Electrician', phone:'01811-000014', place:'Maintenance Room'}
];

var FEE = 6000;
var FEES_KEY = 'hallease_fees';
var FEES_SEED = {'2023331084':3600,'2023331102':6000,'2022231045':6000,'2022331019':2000,'2021231077':6000,'2023431008':0,'2022131056':4500,'2021331033':6000};

var LATE_KEY = 'hallease_late';
var LATE_SEED = [
  {id:1, iso:'2026-10-14', time:'22:45', reg:'2023331084', name:'Tithi', room:'214', reason:'Library', by:'Md. Jalal Uddin'},
  {id:2, iso:'2026-10-06', time:'23:10', reg:'2023331084', name:'Tithi', room:'214', reason:'Family emergency', by:'Md. Jalal Uddin'},
  {id:3, iso:'2026-10-18', time:'22:20', reg:'2022231045', name:'Nusrat Jahan', room:'215', reason:'Lab work', by:'Md. Jalal Uddin'},
  {id:4, iso:'2026-10-19', time:'23:00', reg:'2021331033', name:'Anika Tabassum', room:'210', reason:'Project meeting', by:'Md. Jalal Uddin'}
];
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
