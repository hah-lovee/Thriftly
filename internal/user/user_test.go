package user

import "testing"

func TestUser_RestoreUser(t *testing.T) {
	tests := []struct {
		name  string
		id    ID
		admin bool
	}{
		{"regular user", "u1", false},
		{"admin", "u2", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := RestoreUser(tt.id, tt.admin)

			if u.ID() != tt.id {
				t.Errorf("ID() = %q, want %q", u.ID(), tt.id)
			}
			if u.Admin() != tt.admin {
				t.Errorf("Admin() = %v, want %v", u.Admin(), tt.admin)
			}
		})
	}
}

func TestUser_GenUUID(t *testing.T) {
	a := GenUUID()
	b := GenUUID()

	if a == "" {
		t.Error("GenUUID() returned empty id")
	}
	if a == b {
		t.Errorf("GenUUID() returned the same id twice: %q", a)
	}
}
