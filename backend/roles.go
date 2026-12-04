package main

// Account roles stored in users.role
const (
	RoleStudent          = "student"
	RoleProvost          = "provost"
	RoleAdminDining      = "admin_dining"
	RoleAdminPayment     = "admin_payment"
	RoleAdminMaintenance = "admin_maintenance"
	RoleStaff            = "staff"
	RoleSecurity         = "security"
)

// Admin panel areas -> who may use them. The provost may use all of them.
//
//	dining      : dining admin
//	payment     : payment admin
//	maintenance : maintenance admin (notices + complaint box)
var (
	DiningRoles      = []string{RoleProvost, RoleAdminDining}
	PaymentRoles     = []string{RoleProvost, RoleAdminPayment}
	MaintenanceRoles = []string{RoleProvost, RoleAdminMaintenance}
	ProvostOnly      = []string{RoleProvost}
	AnyAdminRoles    = []string{RoleProvost, RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance}
)

// Only the Provost may create personnel accounts, and only these non-student roles
// can be assigned through POST /api/admin/people.
var assignablePersonnelRoles = map[string]struct{}{
	RoleStaff:            {},
	RoleSecurity:         {},
	RoleAdminDining:      {},
	RoleAdminPayment:     {},
	RoleAdminMaintenance: {},
}

func isAssignablePersonnelRole(role string) bool {
	_, ok := assignablePersonnelRoles[role]
	return ok
}
