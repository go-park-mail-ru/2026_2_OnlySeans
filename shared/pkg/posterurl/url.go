package posterurl

import "net/url"

func ForFilm(externalURL, storageKey *string) *string {
	if externalURL != nil && *externalURL != "" {
		return externalURL
	}

	if storageKey == nil || *storageKey == "" {
		return nil
	}

	asset := url.URL{Path: "/static/" + *storageKey}
	path := asset.String()

	return &path
}
