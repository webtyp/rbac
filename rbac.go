package rbac

import (
	"webtyp.com/model"
	"webtyp.com/orm"
	"webtyp.com/storage"
)

func (m *Service) CreateRole(projectID, id string, code model.RoleCode, name, description string) error {
	// Check if role already exists by (projectID, id) -> upsert path
	existingByID, err := m.GetRole(projectID, id)
	if err == nil {
		// Existing role by ID found. Verify code is not taken by another role ID.
		existingByCode, codeErr := m.GetRoleByCode(projectID, code)
		if codeErr == nil && existingByCode.Id != id {
			return ErrDuplicateRoleCode
		}
		if codeErr != nil && !IsRoleNotFound(codeErr) && !orm.IsNotFound(codeErr) {
			return codeErr
		}
		existingByID.Code = string(code)
		existingByID.Name = name
		existingByID.Description = description
		return m.db.Update(existingByID, orm.Eq(Role_.ProjectId, existingByID.ProjectId), orm.Eq(Role_.Id, existingByID.Id))
	}
	if err != nil && !IsRoleNotFound(err) && !orm.IsNotFound(err) {
		return err
	}

	// New role by ID. Check if code is already used by another role.
	existingByCode, codeErr := m.GetRoleByCode(projectID, code)
	if codeErr == nil && existingByCode.Id != id {
		return ErrDuplicateRoleCode
	}
	if codeErr != nil && !IsRoleNotFound(codeErr) && !orm.IsNotFound(codeErr) {
		return codeErr
	}

	r := &Role{
		ProjectId:   projectID,
		Id:          id,
		Code:        string(code),
		Name:        name,
		Description: description,
	}
	return m.db.Create(r)
}

// SetRoleSessionTTL sets the role's SessionTtl (seconds; 0 reverts to "use
// the caller's default"). See RoleModel's session_ttl comment for the
// most-restrictive-wins policy a caller applies across a user's roles.
func (m *Service) SetRoleSessionTTL(projectID, id string, ttl int64) error {
	r := &Role{}
	qb := m.db.Query(r).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Id).Eq(id)
	err := qb.ReadOne()
	if err != nil {
		return err
	}
	r.SessionTtl = ttl
	return m.db.Update(r, orm.Eq(Role_.ProjectId, r.ProjectId), orm.Eq(Role_.Id, r.Id))
}

// SetRoleTone sets the role's categorical colour tone (a webtyp.com/color.Tone name;
// empty lets the UI suggest one from the role code).
func (m *Service) SetRoleTone(projectID, id, tone string) error {
	r := &Role{}
	qb := m.db.Query(r).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Id).Eq(id)
	err := qb.ReadOne()
	if err != nil {
		return err
	}
	r.Tone = tone
	return m.db.Update(r, orm.Eq(Role_.ProjectId, r.ProjectId), orm.Eq(Role_.Id, r.Id))
}

func (m *Service) GetRole(projectID, id string) (*Role, error) {
	r := &Role{}
	qb := m.db.Query(r).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Id).Eq(id)
	if err := qb.ReadOne(); err != nil {
		return nil, err
	}
	return r, nil
}

func (m *Service) DeleteRole(projectID, id string) error {
	qb := m.db.Query(&Role{}).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Id).Eq(id)
	var roles RoleList
	err := qb.ReadList(&roles)
	if err != nil {
		return err
	}
	if len(roles) == 0 {
		return ErrRoleNotFound
	}
	r := roles[0]

	// Delete from link tables first to simulate cascade, since webtyp/orm doesn't cascade automatically like PRAGMA foreign_keys = ON does unless DB level handles it
	urQb := m.db.Query(&UserRole{}).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.RoleId).Eq(id)
	var urs UserRoleList
				_ = urQb.ReadList(&urs)
	for _, ur := range urs {
		m.db.Delete(ur, orm.Eq(UserRole_.ProjectId, ur.ProjectId), orm.Eq(UserRole_.UserId, ur.UserId), orm.Eq(UserRole_.RoleId, ur.RoleId))
	}

	rpQb := m.db.Query(&RolePermission{}).Where(RolePermission_.ProjectId).Eq(projectID).Where(RolePermission_.RoleId).Eq(id)
	var rps RolePermissionList
				_ = rpQb.ReadList(&rps)
	for _, rp := range rps {
		m.db.Delete(rp, orm.Eq(RolePermission_.ProjectId, rp.ProjectId), orm.Eq(RolePermission_.RoleId, rp.RoleId), orm.Eq(RolePermission_.PermissionId, rp.PermissionId))
	}

	err = m.db.Delete(r, orm.Eq(Role_.ProjectId, r.ProjectId), orm.Eq(Role_.Id, r.Id))
	if err == nil {
		m.ucache.InvalidateByRole(id)
	}
	return err
}

// DeleteRoleByCode borra el rol y todas sus asignaciones. ErrRoleNotFound si
// el code no existe en el proyecto.
func (m *Service) DeleteRoleByCode(projectID string, code model.RoleCode) error {
	role, err := m.GetRoleByCode(projectID, code)
	if err != nil {
		return err
	}
	return m.DeleteRole(projectID, role.Id)
}

func (m *Service) CreatePermission(projectID, id, name string, resource model.Resource, action model.Action) error {
	p := &Permission{
		ProjectId: projectID,
		Id:        id,
		Name:      name,
		Resource:  string(resource),
		Action:    action.String(),
	}
	// Look first, never "insert and ignore the duplicate": inside a transaction (an import) PostgreSQL aborts the
	// whole transaction on the failed INSERT, even if the error is ignored here.
	existing := &Permission{}
	qb := m.db.Query(existing).Where(Permission_.ProjectId).Eq(projectID).Where(Permission_.Id).Eq(id)
	err := qb.ReadOne()
	switch {
	case err == nil:
		existing.Name = name
		existing.Resource = string(resource)
		existing.Action = action.String()
		return m.db.Update(existing, orm.Eq(Permission_.ProjectId, existing.ProjectId), orm.Eq(Permission_.Id, existing.Id))
	case orm.IsNotFound(err):
		return m.db.Create(p)
	default:
		return err
	}
}

func (m *Service) GetPermission(projectID, id string) (*Permission, error) {
	p := &Permission{}
	qb := m.db.Query(p).Where(Permission_.ProjectId).Eq(projectID).Where(Permission_.Id).Eq(id)
	if err := qb.ReadOne(); err != nil {
		return nil, err
	}
	return p, nil
}

func (m *Service) DeletePermission(projectID, id string) error {
	p := &Permission{}
	qb := m.db.Query(p).Where(Permission_.ProjectId).Eq(projectID).Where(Permission_.Id).Eq(id)
	err := qb.ReadOne()
	if err != nil {
		return err
	}

	err = m.db.Delete(p, orm.Eq(Permission_.ProjectId, p.ProjectId), orm.Eq(Permission_.Id, p.Id))
	if err == nil {
		m.ucache.InvalidateByPermission(id)
	}
	return err
}

func (m *Service) AssignRole(projectID, userID, roleID string) error {
	ur := &UserRole{
		ProjectId: projectID,
		UserId:    userID,
		RoleId:    roleID,
	}
	// Look first (see CreatePermission): an INSERT that fails aborts the caller's transaction.
	if m.db.Query(&UserRole{}).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.UserId).Eq(userID).Where(UserRole_.RoleId).Eq(roleID).ReadOne() == nil {
		return nil // already assigned
	}
	if err := m.db.Create(ur); err != nil {
		return err
	}
	m.ucache.Delete(projectID, userID) // Invalidate user to reload roles
	return nil
}

func (m *Service) RevokeRole(projectID, userID, roleID string) error {
	ur := &UserRole{}
	qb := m.db.Query(ur).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.UserId).Eq(userID).Where(UserRole_.RoleId).Eq(roleID)
	err := qb.ReadOne()
	if err != nil {
		if orm.IsNotFound(err) || storage.IsNoRows(err) {
			return nil
		}
		return err
	}
	err = m.db.Delete(ur, orm.Eq(UserRole_.ProjectId, ur.ProjectId), orm.Eq(UserRole_.UserId, ur.UserId), orm.Eq(UserRole_.RoleId, ur.RoleId))
	if err == nil {
		m.ucache.Delete(projectID, userID)
	}
	return err
}

// RevokeRoleByCode quita el rol identificado por su code al usuario dentro
// del proyecto. Es el par de AssignRoleByCode y el camino que debe usar un
// consumidor que habla en codes — nunca borrar la fila UserRole a mano: el
// borrado directo NO invalida el caché de permisos y deja concediendo
// accesos ya revocados.
//
// Idempotente: revocar un rol que el usuario no tiene no es un error.
// ErrRoleNotFound si el code no existe en el proyecto.
func (m *Service) RevokeRoleByCode(projectID, userID string, code model.RoleCode) error {
	role, err := m.GetRoleByCode(projectID, code)
	if err != nil {
		return err
	}
	return m.RevokeRole(projectID, userID, role.Id)
}

// AssignRoleByCode concede el rol identificado por su code. Idempotente.
// ErrRoleNotFound si el code no existe en el proyecto — a diferencia de
// CreateRole, NO lo crea: conceder un rol y definirlo son decisiones
// distintas y mezclarlas hace que un typo en el code cree un rol vacío.
func (m *Service) AssignRoleByCode(projectID, userID string, code model.RoleCode) error {
	role, err := m.GetRoleByCode(projectID, code)
	if err != nil {
		return err
	}
	return m.AssignRole(projectID, userID, role.Id)
}

// UsersInRole devuelve los ids de usuario que tienen el rol. Sólo ids: este
// paquete no conoce la tabla de usuarios (ver ARCHITECTURE.md), así que
// resolver perfiles es del consumidor.
func (m *Service) UsersInRole(projectID string, code model.RoleCode) ([]string, error) {
	role, err := m.GetRoleByCode(projectID, code)
	if err != nil {
		return nil, err
	}

	qb := m.db.Query(&UserRole{}).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.RoleId).Eq(role.Id)
	var urs UserRoleList
	err = qb.ReadList(&urs)
	if err != nil {
		return nil, err
	}

	userIDs := make([]string, 0, len(urs))
	for _, ur := range urs {
		userIDs = append(userIDs, ur.UserId)
	}
	return userIDs, nil
}

// RoleUserCount devuelve cuántos usuarios tienen el rol, sin traerlos.
func (m *Service) RoleUserCount(projectID string, code model.RoleCode) (int64, error) {
	role, err := m.GetRoleByCode(projectID, code)
	if err != nil {
		return 0, err
	}

	qb := m.db.Query(&UserRole{}).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.RoleId).Eq(role.Id)
	var urs UserRoleList
	err = qb.ReadList(&urs)
	if err != nil {
		return 0, err
	}
	return int64(len(urs)), nil
}

func (m *Service) GetUserRoles(projectID, userID string) ([]Role, error) {
	qbUserRoles := m.db.Query(&UserRole{}).Where(UserRole_.ProjectId).Eq(projectID).Where(UserRole_.UserId).Eq(userID)
	var userRoles UserRoleList
	err := qbUserRoles.ReadList(&userRoles)
	if err != nil {
		return nil, err
	}

	var roleIDs []any
	for _, ur := range userRoles {
		roleIDs = append(roleIDs, ur.RoleId)
	}

	if len(roleIDs) == 0 {
		return []Role{}, nil
	}

	qbRoles := m.db.Query(&Role{}).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Id).In(roleIDs)
	var rolesPtrs RoleList
	err = qbRoles.ReadList(&rolesPtrs)
	if err != nil {
		return nil, err
	}

	roles := make([]Role, len(rolesPtrs))
	for i, r := range rolesPtrs {
		roles[i] = *r
	}
	return roles, nil
}

func (m *Service) AssignPermission(projectID, roleID, permissionID string) error {
	rp := &RolePermission{
		ProjectId:    projectID,
		RoleId:       roleID,
		PermissionId: permissionID,
	}
	// Look first (see CreatePermission): an INSERT that fails aborts the caller's transaction.
	if m.db.Query(&RolePermission{}).Where(RolePermission_.ProjectId).Eq(projectID).Where(RolePermission_.RoleId).Eq(roleID).Where(RolePermission_.PermissionId).Eq(permissionID).ReadOne() == nil {
		return nil // already assigned
	}
	if err := m.db.Create(rp); err != nil {
		return err
	}
	m.ucache.InvalidateByRole(roleID) // Invalidate users with this role
	return nil
}

type RBACObject interface {
	HandlerName() string
	AllowedRoles(action model.Action) []model.RoleCode
}

// ListRoles returns every role of projectID, ordered by code. A project with
// no roles returns an empty slice and a nil error.
//
// Example: roles, err := svc.ListRoles("mjosefa-cms")
func (m *Service) ListRoles(projectID string) ([]Role, error) {
	qb := m.db.Query(&Role{}).Where(Role_.ProjectId).Eq(projectID).OrderBy(Role_.Code).Asc()
	var ptrs RoleList
	err := qb.ReadList(&ptrs)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, len(ptrs))
	for i, r := range ptrs {
		roles[i] = *r
	}
	return roles, nil
}

func (m *Service) GetRoleByCode(projectID string, code model.RoleCode) (*Role, error) {
	qb := m.db.Query(&Role{}).Where(Role_.ProjectId).Eq(projectID).Where(Role_.Code).Eq(string(code))
	var roles RoleList
	err := qb.ReadList(&roles)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, ErrRoleNotFound
	}
	if len(roles) > 1 {
		return nil, ErrDuplicateRoleCode
	}
	return roles[0], nil
}

// Register builds permissions from handlers' declared resource/action
// grants and assigns them to the roles those handlers name — policy stays
// with the caller (see README: "Policy belongs to the consumer"); rbac
// only persists what Register is told.
func (m *Service) Register(projectID string, handlers ...RBACObject) error {
	return registerRBAC(m, projectID, handlers...)
}

func registerRBAC(m *Service, projectID string, handlers ...RBACObject) error {
	actions := []model.Action{model.Create, model.Read, model.Update, model.Delete}
	for _, h := range handlers {
		resource := h.HandlerName()
		for _, action := range actions {
			roles := h.AllowedRoles(action)
			if len(roles) == 0 {
				continue
			}

			permID := resource + ":" + action.String()
			if err := m.CreatePermission(projectID, permID, permID, model.Resource(resource), action); err != nil {
				return err
			}

			for _, code := range roles {
				r, err := m.GetRoleByCode(projectID, code)
				if err != nil {
					continue // Role not found, skip assignment
				}
				if err := m.AssignPermission(projectID, r.Id, permID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// SubjectGrants returns every grant subjectID holds within projectID, as stored:
// a wildcard grant stays {Resource: model.Wildcard}, never expanded. Evaluate the
// result with model.AnyGrant — the same rule HasPermission applies — so a server
// and a browser agree on what "*" means. An empty or unknown subject has no
// grants (nil, nil). A stored action that is not a CRUD string is an error, never
// a silently dropped grant.
func (m *Service) SubjectGrants(projectID, subjectID string) ([]model.Grant, error) {
	if subjectID == "" {
		return nil, nil
	}
	g, err := m.subjectGrants(projectID, subjectID)
	if err != nil {
		return nil, err
	}
	grants := make([]model.Grant, 0, len(g.Permissions))
	for _, p := range g.Permissions {
		actions, err := model.ParseAction(p.Action)
		if err != nil {
			return nil, err
		}
		grants = append(grants, model.Grant{Resource: model.Resource(p.Resource), Actions: actions})
	}
	return grants, nil
}

func (m *Service) HasPermission(projectID, subjectID string, resource model.Resource, action model.Action) (bool, error) {
	grants, err := m.SubjectGrants(projectID, subjectID)
	if err != nil {
		return false, err
	}
	return model.AnyGrant(grants, resource, action), nil
}

func (m *Service) subjectGrants(projectID, subjectID string) (*subjectGrants, error) {
	if cached, ok := m.ucache.Get(projectID, subjectID); ok {
		return cached, nil
	}
	g, err := resolveSubjectGrants(m.db, projectID, subjectID)
	if err != nil {
		return nil, err
	}
	m.ucache.Set(projectID, subjectID, g)
	return g, nil
}
