package athena

import (
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

// splitAmpTriple splits an "a&b&c" string into its three fields; missing trailing
// fields come back empty. Nyathena stores both evidence entries
// ("name&description&image") and character data ("name&desc&evidence") this way.
func splitAmpTriple(s string) (first, second, third string) {
	parts := strings.SplitN(s, "&", 3)
	if len(parts) > 0 {
		first = parts[0]
	}
	if len(parts) > 1 {
		second = parts[1]
	}
	if len(parts) > 2 {
		third = parts[2]
	}
	return first, second, third
}

// joinEvidenceEntry builds the stored "name&description&image" evidence entry
// from the three fields a client sends in its add/edit evidence packets.
func joinEvidenceEntry(name, description, image string) string {
	return name + "&" + description + "&" + image
}

// leEvidenceItems converts Nyathena's "name&description&image" evidence strings
// into aolib's typed []LEEvidenceItem.
func leEvidenceItems(ev []string) []aolib.LEEvidenceItem {
	out := make([]aolib.LEEvidenceItem, len(ev))
	for i, s := range ev {
		out[i].Name, out[i].Description, out[i].Image = splitAmpTriple(s)
	}
	return out
}

// scCharDataItems converts Nyathena's "name&desc&evidence" character strings
// into aolib's typed []SCCharDataItem.
func scCharDataItems(strs []string) []aolib.SCCharDataItem {
	out := make([]aolib.SCCharDataItem, len(strs))
	for i, s := range strs {
		out[i].Name, out[i].Desc, out[i].Evidence = splitAmpTriple(s)
	}
	return out
}

// smMusicListItems converts music-name strings into aolib's typed
// []SMMusicListItem.
func smMusicListItems(strs []string) []aolib.SMMusicListItem {
	out := make([]aolib.SMMusicListItem, len(strs))
	for i, s := range strs {
		out[i].Name = s
	}
	return out
}

// fmMusicListItems converts music-name strings into aolib's typed
// []FMMusicListItem for the FM packet (which replaces a client's music list).
func fmMusicListItems(strs []string) []aolib.FMMusicListItem {
	out := make([]aolib.FMMusicListItem, len(strs))
	for i, s := range strs {
		out[i].Name = s
	}
	return out
}

// charAvailabilities converts Nyathena's "0"/"-1" taken flags into aolib's
// typed []CharAvailability.
func charAvailabilities(taken []string) []aolib.CharAvailability {
	out := make([]aolib.CharAvailability, len(taken))
	for i, s := range taken {
		if s == "-1" {
			out[i] = aolib.CharAvailabilityTaken
		} else {
			out[i] = aolib.CharAvailabilityFree
		}
	}
	return out
}
