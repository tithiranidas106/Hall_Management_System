// // HallEase Directory: student search and department filtering.
// // This is demo data. Connect the backend/database later for real records.

// const students = [
//   { name: "Rakib Ahmed", department: "CSE", session: "2020-21", room: "214" },
//   { name: "Sabbir Hossain", department: "CSE", session: "2021-22", room: "108" },
//   { name: "Tanvir Khan", department: "EEE", session: "2020-21", room: "120" },
//   { name: "Imran Hasan", department: "BBA", session: "2022-23", room: "310" },
//   { name: "Mahmudul Islam", department: "English", session: "2021-22", room: "222" },
//   { name: "Arif Chowdhury", department: "CSE", session: "2022-23", room: "105" }
// ];

// const searchForm = document.getElementById("studentSearchForm");
// const searchInput = document.getElementById("studentSearch");
// const departmentFilter = document.getElementById("departmentFilter");
// const resultsArea = document.getElementById("studentResultsArea");
// const resultsContainer = document.getElementById("studentResults");
// const resultsHeading = document.getElementById("resultsHeading");

// function escapeHTML(value) {
//   return String(value).replace(/[&<>"']/g, function (char) {
//     return {
//       "&": "&amp;",
//       "<": "&lt;",
//       ">": "&gt;",
//       '"': "&quot;",
//       "'": "&#39;"
//     }[char];
//   });
// }

// function renderStudents() {
//   const query = searchInput.value.trim().toLowerCase();
//   const selectedDepartment = departmentFilter.value;

//   // Keep results hidden until the user searches or selects a department.
//   if (!query && !selectedDepartment) {
//     resultsArea.hidden = true;
//     resultsContainer.innerHTML = "";
//     return;
//   }

//   const matches = students.filter(function (student) {
//     const searchableText = [
//       student.name,
//       student.room,
//       student.department,
//       student.session
//     ].join(" ").toLowerCase();

//     const matchesQuery = searchableText.includes(query);
//     const matchesDepartment =
//       !selectedDepartment || student.department === selectedDepartment;

//     return matchesQuery && matchesDepartment;
//   });

//   resultsArea.hidden = false;
//   resultsHeading.textContent = "Search Results (" + matches.length + ")";

//   if (matches.length === 0) {
//     resultsContainer.innerHTML = `
//       <div class="empty-results">
//         <p><strong>No students found.</strong></p>
//         <p>Try another name, room number, or department.</p>
//       </div>
//     `;
//     return;
//   }

//   resultsContainer.innerHTML = matches.map(function (student) {
//     const initials = student.name
//       .split(" ")
//       .map(function (part) {
//         return part[0];
//       })
//       .slice(0, 2)
//       .join("");

//     return `
//       <article class="student-result">
//         <div class="person-avatar">${escapeHTML(initials)}</div>
//         <div class="person-details">
//           <h4>${escapeHTML(student.name)}</h4>
//           <p>🎓 Department: ${escapeHTML(student.department)}</p>
//           <p>🚪 Room: ${escapeHTML(student.room)}</p>
//           <p>📚 Session: ${escapeHTML(student.session)}</p>
//         </div>
//       </article>
//     `;
//   }).join("");
// }

// searchForm.addEventListener("submit", function (event) {
//   event.preventDefault();
//   renderStudents();
// });

// searchInput.addEventListener("input", renderStudents);
// departmentFilter.addEventListener("change", renderStudents);
