package booking

import "testing"

func TestMergeMonthlyConfirmedDedupEPriorizaExplicito(t *testing.T) {
	uid1, uid2 := "u-1", "u-2"
	explicit := []ConfirmedPerson{
		{RsvpID: "r1", UserID: &uid1, Name: "Ana", IsFirstTime: true},
		{RsvpID: "rGuest", UserID: nil, Name: "Bia Externa", IsFirstTime: true},
	}
	implicit := []monthlyImplicitPerson{
		{userID: &uid1, name: "Ana"},        // já explícito -> não duplica
		{userID: &uid2, name: "Carla"},      // implícito novo -> entra com rsvpId vazio
		{userID: nil, name: "bia externa"},  // mesmo guest_name lower -> não duplica
		{userID: nil, name: "Externa Nova"}, // externo implícito novo
	}
	got := mergeMonthlyConfirmed(explicit, implicit)
	if len(got) != 4 {
		t.Fatalf("esperado 4 deduplicados, veio %d: %+v", len(got), got)
	}
	if got[0].RsvpID != "r1" || !got[0].IsFirstTime || got[1].RsvpID != "rGuest" {
		t.Fatalf("explícitos perderam ordem/atributos: %+v", got)
	}
	if got[2].UserID == nil || *got[2].UserID != uid2 || got[2].RsvpID != "" || got[2].IsFirstTime {
		t.Fatalf("implícito de membro incorreto: %+v", got[2])
	}
	if got[3].UserID != nil || got[3].Name != "Externa Nova" || got[3].RsvpID != "" {
		t.Fatalf("implícito de externo incorreto: %+v", got[3])
	}
	if empty := mergeMonthlyConfirmed(nil, nil); empty == nil || len(empty) != 0 {
		t.Fatalf("merge vazio deveria retornar slice não-nulo vazio: %#v", empty)
	}
}
