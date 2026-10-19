
    const loginForm = document.getElementById("loginForm");
    const roles = document.querySelectorAll('input[name="role"]');

    const firstLabel = document.getElementById("firstLabel");
    const secondLabel = document.getElementById("secondLabel");

    const firstInput = document.getElementById("firstInput");
    const secondInput = document.getElementById("secondInput");

    roles.forEach(function (role) {
    role.addEventListener("change", function () {

        if (role.value === "student") {
            firstLabel.textContent = "Registration Number / ID";
            firstInput.placeholder = "Enter your registration number or ID";
            firstInput.type = "text";

        } else {
            firstLabel.textContent = "Phone Number";
            firstInput.placeholder = "Enter your phone number";
            firstInput.type = "tel";
        }

        secondLabel.textContent = "Password";
        secondInput.placeholder = "Enter your password";
        secondInput.type = "password";
    });
  });

    loginForm.addEventListener("submit", function (event) {
        event.preventDefault();

        const selectedRole = document.querySelector(
            'input[name="role"]:checked'
        ).value;

        if (selectedRole === "student") {
            window.location.href = "dashboard.html";
        } else {
            alert("This role's login process is not ready yet.");
        }
    });
