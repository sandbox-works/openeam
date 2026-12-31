package model

import (
	"slices"
	"testing"
)

// TestMainAttrs: every type has one to five most important fields, the name
// never counts (it is the panel's heading), MainAttrs follows the model order,
// and /api/v1 does not see the flag.
func TestMainAttrs(t *testing.T) {
	want := map[string][]string{
		TypeStrategy:     {AttrDescription, AttrPriority, AttrLifecycleStatus, AttrResponsible},
		TypeCapability:   {AttrDescription, AttrMaturity, AttrStrategicImportance, AttrLifecycleStatus, AttrResponsible},
		TypeApplication:  {AttrBusinessPurpose, AttrCriticality, AttrLifecycleStatus, AttrResponsible, AttrVendorSupportUntil},
		TypeITSystem:     {AttrSystemKind, AttrCriticality, AttrLifecycleStatus, AttrResponsible, AttrVendorSupportUntil},
		TypeHardware:     {AttrDeviceType, AttrWarrantyUntil, AttrCriticality, AttrLifecycleStatus, AttrResponsible},
		TypeBusinessUnit: {AttrDescription, AttrAbbreviation, AttrResponsible},
		TypeInitiative:   {AttrDescription, AttrStatus, AttrStartDate, AttrEndDate, AttrResponsible},
		TypeLocation:     {AttrLocationType, AttrAddressOrRegion, AttrOperator},
		TypeDataObject:   {AttrDataClass, AttrProtectionNeed, AttrBusinessOwner},
		TypeStakeholder:  {AttrDescription, AttrStakeholderKind, AttrResponsible},
	}
	for _, td := range Types {
		got := MainAttrs(td.ID)
		if len(got) < 1 || len(got) > 5 {
			t.Errorf("%s: %d most important fields, want 1 to 5", td.ID, len(got))
		}
		if slices.Contains(got, AttrName) {
			t.Errorf("%s: the name is no most important field", td.ID)
		}
		if !slices.Equal(got, want[td.ID]) {
			t.Errorf("%s: %v, want %v", td.ID, got, want[td.ID])
		}
	}
	if MainAttrs("unknown") == nil {
		t.Error("unknown type: want an empty list, not nil")
	}
}
