package discussion

import "slices"

const ReactionLimit = 5

var emojis = []string{
	"👍", "❤️", "😂", "😮", "😢", "🔥",
	"👎", "😍", "🤔", "😱", "👏", "🍿",
}

func Emojis() []string {
	return slices.Clone(emojis)
}

func Supports(emoji string) bool {
	return slices.Contains(emojis, emoji)
}
