package rbac

import (
	"webtyp.com/model"
	"webtyp.com/orm"
)

// RoleAuthenticated is held by every subject with a non-empty id, without a UserRole row. Grant it what any signed-in
// person may do; a module declares those grants (DefaultGrants) and the app applies them with SetGrants.
const RoleAuthenticated model.RoleCode = "authenticated"

// SetGrants makes role exist in projectID (id = its code, name = its code) and leaves it holding exactly grants: it
// creates the permissions it needs and takes away every permission of role that grants no longer lists, so a role
// declared narrower in code loses in the database what it held before. Idempotent.
//
//	err := svc.SetGrants(app.TenantID, rbac.RoleAuthenticated, chatroom.DefaultGrants)
func (m *Service) SetGrants(projectID string, role model.RoleCode, grants []model.Grant) error {
	r, err := m.GetRoleByCode(projectID, role)
	if err != nil {
		if IsRoleNotFound(err) || orm.IsNotFound(err) {
			if err := m.CreateRole(projectID, string(role), role, string(role), ""); err != nil {
				return err
			}
			r, err = m.GetRoleByCode(projectID, role)
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}

	roleID := r.Id
	actions := []model.Action{model.Create, model.Read, model.Update, model.Delete}
	var wanted []string

	for _, grant := range grants {
		for _, action := range actions {
			if !grant.Actions.Has(action) {
				continue
			}
			permID := string(grant.Resource) + ":" + action.String()
			wanted = append(wanted, permID)
			_, err := m.GetPermission(projectID, permID)
			if err != nil {
				if IsRoleNotFound(err) || orm.IsNotFound(err) {
					if err := m.CreatePermission(projectID, permID, permID, grant.Resource, action); err != nil {
						return err
					}
				} else {
					return err
				}
			}
			if err := m.AssignPermission(projectID, roleID, permID); err != nil {
				return err
			}
		}
	}

	if err := m.dropPermissionsNotIn(projectID, roleID, wanted); err != nil {
		return err
	}

	m.ucache.InvalidateByRole(roleID)
	if role == RoleAuthenticated {
		m.ucache.Clear()
	}
	return nil
}

func (m *Service) dropPermissionsNotIn(projectID, roleID string, wanted []string) error {
	var held RolePermissionList
	if err := m.db.Query(&RolePermission{}).Where(RolePermission_.ProjectId).Eq(projectID).Where(RolePermission_.RoleId).Eq(roleID).ReadList(&held); err != nil {
		return err
	}
	for _, rp := range held {
		if contains(wanted, rp.PermissionId) {
			continue
		}
		if err := m.db.Delete(rp, orm.Eq(RolePermission_.ProjectId, rp.ProjectId), orm.Eq(RolePermission_.RoleId, rp.RoleId), orm.Eq(RolePermission_.PermissionId, rp.PermissionId)); err != nil {
			return err
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
