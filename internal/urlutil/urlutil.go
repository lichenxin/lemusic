package urlutil

import "strings"

// ExtFromURL extracts the audio extension from a URL's path suffix.
func ExtFromURL(link string) string {
	low := strings.ToLower(link)
	if q := strings.Index(low, "?"); q >= 0 {
		low = low[:q]
	}
	for _, ext := range []string{"flac", "mp3", "m4a", "ogg", "wav", "ape"} {
		if strings.HasSuffix(low, "."+ext) {
			return ext
		}
	}
	return ""
}
