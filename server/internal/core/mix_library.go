package core

import (
	"slices"
	"time"
)

// A 素材库 is the user's videos and pictures on one subject (秦妈火锅), cut
// into slices that AI混剪 draws from as often as they like. Nothing is cut
// until a mix is made: a slice is a video and its number (mixplan.Pool).

const (
	MaxLibraries     = 50
	MaxLibraryFiles  = 30
	MaxLibrarySlices = 300
)

// MixLibrary is a row of mix_libraries, as the user has it.
type MixLibrary struct {
	Title    string        `json:"title"`
	Piece    float64       `json:"piece"`
	Files    []LibraryFile `json:"files"`
	Slices   int           `json:"slices"` // that a mix may draw from, as last saved
	Deleted  bool          `json:"deleted"`
	ActiveAt time.Time     `json:"activeAt"`
}

// LibraryFile is one of its materials, with the slices thrown out (Off) and
// those kept for the opening and the ending, by number.
type LibraryFile struct {
	Asset string `json:"asset"`
	Off   []int  `json:"off,omitempty"`
	Open  []int  `json:"open,omitempty"`
	End   []int  `json:"end,omitempty"`
	// AgreedAt is when the user said they may use a video fetched by its link
	// (AgreedBy the account that did); set by the server.
	AgreedAt *time.Time `json:"agreedAt,omitempty"`
}

// Marked keeps to slices that there are, each in one of the three.
func (f *LibraryFile) Marked(slicesOf int) {
	taken := map[int]bool{}
	for _, list := range []*[]int{&f.Off, &f.Open, &f.End} {
		kept := []int{}
		for _, k := range *list {
			if k >= 0 && k < slicesOf && !taken[k] {
				kept, taken[k] = append(kept, k), true
			}
		}
		slices.Sort(kept)
		if *list = kept; len(kept) == 0 {
			*list = nil
		}
	}
}
