package rbac

import "webtyp.com/model"

// GrantsForUse translates a ModuleUse into the RBAC grants for every entity of def that allows operations. Only
// ManagesEverything deletes and ReadsOnly and VisitsWithoutAccount only read; on an entity that declares StaffAlsoDeletes the working roles delete too.
// A module that lists Uses grants nothing to a role whose use is not listed; ManagesEverything is always granted.
func GrantsForUse(def model.ModuleDefinition, use model.ModuleUse) []model.Grant {
	if use != model.ManagesEverything && len(def.Uses) > 0 && !usesInclude(def.Uses, use) {
		return nil
	}
	var mask model.Action
	switch use {
	case model.ManagesEverything:
		mask = model.AllActions
	case model.WorksWithAllRecords, model.SeesOwnRecords:
		mask = model.Create | model.Read | model.Update
	case model.VisitsWithoutAccount, model.ReadsOnly:
		mask = model.Read
	default:
		return nil
	}
	var grants []model.Grant
	for i := range def.Entities {
		e := &def.Entities[i]
		entityMask := mask
		if e.StaffAlsoDeletes && (use == model.WorksWithAllRecords || use == model.SeesOwnRecords) {
			entityMask |= model.Delete
		}
		actions := e.Allow & entityMask
		if actions == 0 {
			continue
		}
		res := model.ResourceOf(e)
		if res == "" && e.Name != "" {
			res = model.Resource(e.Name)
		}
		if res == "" {
			continue
		}
		grants = append(grants, model.Grant{Resource: res, Actions: actions})
	}
	return grants
}

func usesInclude(uses []model.ModuleUse, u model.ModuleUse) bool {
	for _, x := range uses {
		if x == u {
			return true
		}
	}
	return false
}
