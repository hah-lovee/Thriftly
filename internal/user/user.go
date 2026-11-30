package user

import "github.com/google/uuid"

type ID string

type User struct {
	id    ID
	admin bool
}

func RestoreUser(id ID, admin bool) *User {
	return &User{id: id, admin: admin}
}

func (u *User) ID() ID {
	return u.id
}

func (u *User) Admin() bool {
	return u.admin
}

func GenUUID() ID {
	return ID(uuid.New().String())
}
