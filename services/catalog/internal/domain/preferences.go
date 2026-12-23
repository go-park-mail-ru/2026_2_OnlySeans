package domain

import "errors"

var ErrInvalidPreferences = errors.New("invalid preferences")

type CatalogView string

const (
	CatalogViewGrid CatalogView = "grid"
	CatalogViewList CatalogView = "list"
)

type Preferences struct {
	SidebarCollapsed *bool
	HideAdultSearch  *bool
	CatalogView      *CatalogView
}

type PreferenceUpdate struct {
	SidebarCollapsed *bool
	HideAdultSearch  *bool
	CatalogView      *CatalogView
}

func (update PreferenceUpdate) Validate() error {
	count := 0
	if update.SidebarCollapsed != nil {
		count++
	}

	if update.CatalogView != nil {
		count++
	}

	if update.HideAdultSearch != nil {
		count++
	}

	if count != 1 {
		return ErrInvalidPreferences
	}

	if update.CatalogView != nil {
		switch *update.CatalogView {
		case CatalogViewGrid, CatalogViewList:
		default:
			return ErrInvalidPreferences
		}
	}

	return nil
}
