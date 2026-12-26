package rbac

// Role identifies a member's privilege level within an organization.
type Role string

const (
	RoleOwner    Role = "owner"
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"
)

// Permission identifies a gated action inside an organization.
type Permission string

const (
	PermOrgRead     Permission = "org:read"
	PermOrgManage   Permission = "org:manage"
	PermMemberRead  Permission = "member:read"
	PermMemberWrite Permission = "member:write"
	PermTokenManage Permission = "token:manage"
	PermDeviceRead  Permission = "device:read"
	PermDeviceWrite Permission = "device:write"
	PermTaskRead    Permission = "task:read"
	PermTaskCreate  Permission = "task:create"
	PermTaskCancel  Permission = "task:cancel"
	PermAuditRead   Permission = "audit:read"
	PermRulesManage Permission = "rules:manage"
)

// ValidRole reports whether r is a supported RBAC role.
func ValidRole(r Role) bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleOperator, RoleViewer:
		return true
	default:
		return false
	}
}

// Allow returns true when role grants permission p.
func Allow(r Role, p Permission) bool {
	switch r {
	case RoleOwner:
		return true
	case RoleAdmin:
		return true
	case RoleOperator:
		switch p {
		case PermOrgRead, PermMemberRead, PermDeviceRead, PermTaskRead, PermTaskCreate, PermTaskCancel, PermAuditRead:
			return true
		default:
			return false
		}
	case RoleViewer:
		switch p {
		case PermOrgRead, PermMemberRead, PermDeviceRead, PermTaskRead:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

// CanAssignRole prevents non-owners from assigning or removing owner privileges.
func CanAssignRole(actor, target Role) bool {
	if !ValidRole(target) {
		return false
	}
	switch actor {
	case RoleOwner:
		return true
	case RoleAdmin:
		return target != RoleOwner
	default:
		return false
	}
}
