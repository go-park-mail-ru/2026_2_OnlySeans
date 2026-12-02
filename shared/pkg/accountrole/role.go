package accountrole

type Role string

const (
	Reader Role = "reader"
	Editor Role = "editor"
	Admin  Role = "admin"
)

func (role Role) CanEditCatalog() bool {
	return role == Admin || role == Editor
}
