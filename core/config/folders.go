// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package config

import (
	"sort"
	"strings"

	"github.com/alptekinsunnetci/Portolan/core/i18n"
)

// FOLDERS of saved connections.
//
// A folder is a path of names joined with "/" ("Customers/ACME/Web"). A
// connection names its folder in Profile.Folder; the store also keeps the
// folders the user created, so an empty folder stays until it is deleted.
// Every ancestor of a folder in use is a folder too.

// MaxFolderName is the longest folder name accepted (in characters).
const MaxFolderName = 100

// MaxFolderDepth is the deepest nesting accepted.
const MaxFolderDepth = 16

// ErrFolderInvalid is returned for an empty or malformed folder name.
var ErrFolderInvalid = i18n.E("Geçerli bir klasör adı girin.")

// ErrFolderInsideItself is returned when a folder would move into itself.
var ErrFolderInsideItself = i18n.E("Bir klasör kendi içine taşınamaz.")

// ErrProfileNotFound is returned when none of the connections asked for exists.
var ErrProfileNotFound = i18n.E("Kayıtlı bağlantı bulunamadı.")

// ValidFolder reports whether p, once normalised, is a usable folder path.
func ValidFolder(p string) bool { return checkFolder(NormalizeFolder(p)) == nil }

// NormalizeFolder cleans a folder path: names are trimmed, empty ones
// dropped, and the result joined with "/". "" is the top level.
func NormalizeFolder(p string) string {
	parts := strings.Split(p, "/")
	kept := parts[:0]
	for _, name := range parts {
		name = strings.Join(strings.Fields(name), " ")
		if name != "" {
			kept = append(kept, name)
		}
	}
	return strings.Join(kept, "/")
}

// ValidFolderName reports whether name can be used as one folder name.
func ValidFolderName(name string) bool {
	name = strings.TrimSpace(name)
	n := len([]rune(name))
	return n > 0 && n <= MaxFolderName && !strings.Contains(name, "/")
}

// checkFolder validates a normalised, non-empty folder path.
func checkFolder(p string) error {
	if p == "" {
		return ErrFolderInvalid
	}
	parts := strings.Split(p, "/")
	if len(parts) > MaxFolderDepth {
		return ErrFolderInvalid
	}
	for _, name := range parts {
		if !ValidFolderName(name) {
			return ErrFolderInvalid
		}
	}
	return nil
}

// FolderParent is the folder that contains p ("" for a top-level folder).
func FolderParent(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// isInFolder reports whether p is folder or below it.
func isInFolder(p, folder string) bool {
	return p == folder || strings.HasPrefix(p, folder+"/")
}

// lessFolder sorts folders name by name, ignoring case, parents first.
func lessFolder(a, b string) bool {
	pa, pb := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		la, lb := strings.ToLower(pa[i]), strings.ToLower(pb[i])
		if la != lb {
			return la < lb
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

// withAncestors adds p and every folder above it to set.
func withAncestors(set map[string]bool, p string) {
	for p != "" {
		set[p] = true
		p = FolderParent(p)
	}
}

func sortedFolders(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return lessFolder(out[i], out[j]) })
	return out
}

// setFolders loads the created folders, cleaned and without duplicates.
func (s *Store) setFolders(list []string) {
	set := map[string]bool{}
	for _, p := range list {
		if p = NormalizeFolder(p); checkFolder(p) == nil {
			withAncestors(set, p)
		}
	}
	s.folders = sortedFolders(set)
}

// addFolder records a folder (and its parents) without saving.
func (s *Store) addFolder(p string) {
	if p == "" {
		return
	}
	set := map[string]bool{}
	for _, f := range s.folders {
		set[f] = true
	}
	withAncestors(set, p)
	s.folders = sortedFolders(set)
}

// Folders returns every folder: the ones created and the ones connections
// are filed in, with their parents, sorted.
func (s *Store) Folders() []string {
	set := map[string]bool{}
	for _, f := range s.folders {
		set[f] = true
	}
	for _, p := range s.Profiles {
		withAncestors(set, p.Folder)
	}
	return sortedFolders(set)
}

// CreateFolder adds a folder (and its parents) and saves.
func (s *Store) CreateFolder(p string) error {
	if s.Locked() {
		return ErrLocked
	}
	p = NormalizeFolder(p)
	if err := checkFolder(p); err != nil {
		return err
	}
	s.addFolder(p)
	return s.Save()
}

// moveFolderPath maps p, which is from or below it, to the same place under to.
func moveFolderPath(p, from, to string) string {
	rest := strings.TrimPrefix(p, from)
	if to == "" {
		return strings.TrimPrefix(rest, "/")
	}
	return to + rest
}

// RenameFolder renames or moves a folder with everything in it: its
// subfolders and the connections filed in them. Moving onto an existing
// folder merges the two.
func (s *Store) RenameFolder(from, to string) error {
	if s.Locked() {
		return ErrLocked
	}
	from, to = NormalizeFolder(from), NormalizeFolder(to)
	if err := checkFolder(from); err != nil {
		return err
	}
	if err := checkFolder(to); err != nil {
		return err
	}
	if from == to {
		return nil
	}
	if isInFolder(to, from) {
		return ErrFolderInsideItself
	}
	if len(strings.Split(to, "/"))+s.depthBelow(from) > MaxFolderDepth {
		return ErrFolderInvalid
	}
	set := map[string]bool{}
	for _, f := range s.folders {
		if isInFolder(f, from) {
			f = moveFolderPath(f, from, to)
		}
		withAncestors(set, f)
	}
	withAncestors(set, to)
	for _, p := range s.Profiles {
		if isInFolder(p.Folder, from) {
			p.Folder = moveFolderPath(p.Folder, from, to)
		}
	}
	s.folders = sortedFolders(set)
	return s.Save()
}

// depthBelow is how many levels of folders lie below p (0 for a leaf).
func (s *Store) depthBelow(p string) int {
	deepest := 0
	base := len(strings.Split(p, "/"))
	for _, f := range s.Folders() {
		if strings.HasPrefix(f, p+"/") {
			deepest = max(deepest, len(strings.Split(f, "/"))-base)
		}
	}
	return deepest
}

// DeleteFolder removes a folder. What it held moves up one level: its
// connections and subfolders go into the folder that contained it, so
// nothing saved is lost.
func (s *Store) DeleteFolder(p string) error {
	if s.Locked() {
		return ErrLocked
	}
	p = NormalizeFolder(p)
	if err := checkFolder(p); err != nil {
		return err
	}
	parent := FolderParent(p)
	set := map[string]bool{}
	for _, f := range s.folders {
		switch {
		case f == p:
			continue
		case strings.HasPrefix(f, p+"/"):
			f = moveFolderPath(f, p, parent)
		}
		withAncestors(set, f)
	}
	for _, pr := range s.Profiles {
		if isInFolder(pr.Folder, p) {
			pr.Folder = moveFolderPath(pr.Folder, p, parent)
		}
	}
	// The parent stays even if it is empty now.
	withAncestors(set, parent)
	s.folders = sortedFolders(set)
	return s.Save()
}

// MoveProfiles files the given connections in folder ("" = top level).
func (s *Store) MoveProfiles(ids []string, folder string) error {
	if s.Locked() {
		return ErrLocked
	}
	folder = NormalizeFolder(folder)
	if folder != "" {
		if err := checkFolder(folder); err != nil {
			return err
		}
	}
	found := false
	for _, id := range ids {
		if p := s.Get(id); p != nil {
			p.Folder = folder
			found = true
		}
	}
	if !found {
		return ErrProfileNotFound
	}
	s.addFolder(folder)
	return s.Save()
}
