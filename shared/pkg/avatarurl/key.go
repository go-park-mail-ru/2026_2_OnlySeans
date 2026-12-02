package avatarurl

import "regexp"

var unprefixedKey = regexp.MustCompile(`^[0-9a-f]{32}\.(jpg|png)$`)

func IsUnprefixedKey(key string) bool {
	return unprefixedKey.MatchString(key)
}
