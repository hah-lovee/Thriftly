package user

type ID string

type User struct {
	id       ID
	username string
}

func (u *User) ID() ID {
	return u.id
}
