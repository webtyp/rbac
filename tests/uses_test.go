package tests

import (
	"testing"

	"webtyp.com/model"
	"webtyp.com/rbac"
)

func TestUses_GrantsForUseCoversEachMode(t *testing.T) {
	def := model.ModuleDefinition{
		Name: "client_directory",
		Entities: []model.Definition{
			{
				Name:  "client",
				Allow: model.AllActions,
				Fields: model.Fields{
					{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
				},
			},
			{
				Name:  "internal_note",
				Allow: model.Read,
				Fields: model.Fields{
					{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
				},
			},
			{
				Name:  "client_option",
				Wire:  true,
				Allow: model.Read,
				Fields: model.Fields{
					{Name: "id", Type: model.Text()},
				},
			},
		},
	}

	admin := rbac.GrantsForUse(def, model.ManagesEverything)
	if len(admin) != 3 || admin[0].Actions != model.AllActions || admin[1].Actions != model.Read || admin[2].Resource != "client_option" || admin[2].Actions != model.Read {
		t.Fatalf("unexpected admin grants: %+v", admin)
	}

	staff := rbac.GrantsForUse(def, model.WorksWithAllRecords)
	if len(staff) != 3 || staff[0].Actions != (model.Create|model.Read|model.Update) {
		t.Fatalf("unexpected staff grants: %+v", staff)
	}

	client := rbac.GrantsForUse(def, model.SeesOwnRecords)
	if len(client) != 3 || client[0].Actions != (model.Create|model.Read|model.Update) {
		t.Fatalf("unexpected client grants: %+v", client)
	}

	visitor := rbac.GrantsForUse(def, model.VisitsWithoutAccount)
	if len(visitor) != 3 || visitor[0].Actions != model.Read {
		t.Fatalf("unexpected visitor grants: %+v", visitor)
	}

	if none := rbac.GrantsForUse(def, 0); none != nil {
		t.Fatalf("expected nil for zero ModuleUse, got %+v", none)
	}
}

func TestUses_StaffAlsoDeletesGivesTheWorkingRolesDeleteOnThatEntityOnly(t *testing.T) {
	id := model.Fields{{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}}}
	def := model.ModuleDefinition{
		Name: "clinical_encounter",
		Entities: []model.Definition{
			{Name: "medical_history", Allow: model.AllActions, Fields: id},
			{Name: "attachment", Allow: model.Create | model.Read | model.Delete, StaffAlsoDeletes: true, Fields: id},
		},
	}
	for _, use := range []model.ModuleUse{model.WorksWithAllRecords, model.SeesOwnRecords} {
		g := rbac.GrantsForUse(def, use)
		if len(g) != 2 || g[0].Actions != (model.Create|model.Read|model.Update) {
			t.Fatalf("use %d: the record without StaffAlsoDeletes keeps C|R|U, got %+v", use, g)
		}
		if g[1].Actions != (model.Create | model.Read | model.Delete) {
			t.Fatalf("use %d: the attachment gets Delete, got %+v", use, g[1])
		}
	}
	if g := rbac.GrantsForUse(def, model.VisitsWithoutAccount); g[1].Actions != model.Read {
		t.Fatalf("a visitor never deletes: got %+v", g[1])
	}
}

func sampleModuleDef(uses ...model.ModuleUse) model.ModuleDefinition {
	return model.ModuleDefinition{
		Name: "client_directory",
		Uses: uses,
		Entities: []model.Definition{
			{
				Name:  "client",
				Allow: model.AllActions,
				Fields: model.Fields{
					{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
				},
			},
			{
				Name:  "internal_note",
				Allow: model.Read,
				Fields: model.Fields{
					{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
				},
			},
			{
				Name:  "client_option",
				Wire:  true,
				Allow: model.Read,
				Fields: model.Fields{
					{Name: "id", Type: model.Text()},
				},
			},
		},
	}
}

func TestGrantsForUse_UseNotListedGrantsNothing(t *testing.T) {
	def := sampleModuleDef(model.ManagesEverything)
	if got := rbac.GrantsForUse(def, model.WorksWithAllRecords); got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

func TestGrantsForUse_ListedUseGrants(t *testing.T) {
	def := sampleModuleDef(model.ManagesEverything, model.WorksWithAllRecords)
	got := rbac.GrantsForUse(def, model.WorksWithAllRecords)
	if len(got) != 3 || got[0].Actions != (model.Create|model.Read|model.Update) || got[1].Actions != model.Read || got[2].Resource != "client_option" {
		t.Fatalf("unexpected grants: %+v", got)
	}
}

func TestGrantsForUse_EmptyUsesGrantsAll(t *testing.T) {
	def := sampleModuleDef()
	got := rbac.GrantsForUse(def, model.WorksWithAllRecords)
	if len(got) != 3 || got[0].Actions != (model.Create|model.Read|model.Update) {
		t.Fatalf("unexpected grants: %+v", got)
	}
}

func TestGrantsForUse_AdminAlwaysGranted(t *testing.T) {
	def := sampleModuleDef(model.SeesOwnRecords)
	got := rbac.GrantsForUse(def, model.ManagesEverything)
	if len(got) != 3 || got[0].Actions != model.AllActions {
		t.Fatalf("unexpected admin grants: %+v", got)
	}
}

func TestUses_ReadsOnlyGrantsReadAndNothingElse(t *testing.T) {
	id := model.Fields{{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}}}
	def := model.ModuleDefinition{
		Name: "organization",
		Entities: []model.Definition{
			{Name: "profile", Allow: model.Create | model.Read | model.Update, Fields: id},
			{Name: "logo", Allow: model.Create | model.Read | model.Delete, StaffAlsoDeletes: true, Fields: id},
		},
	}
	g := rbac.GrantsForUse(def, model.ReadsOnly)
	if len(g) != 2 || g[0].Actions != model.Read || g[1].Actions != model.Read {
		t.Fatalf("ReadsOnly must grant Read only, even where staff also deletes: got %+v", g)
	}
}
