package services

import (
	"log/slog"

	"katmusic/internal/meta"
)

// TagService shows a file's details and edits its tags (the track details
// panel).
type TagService struct {
	libs *LibraryService
	ps   *PlayerService
}

// NewTagService creates the service. After a save it re-indexes the file in
// libs and refreshes the queue entries in ps.
func NewTagService(libs *LibraryService, ps *PlayerService) *TagService {
	return &TagService{libs: libs, ps: ps}
}

// Details reads the tags and audio properties of the file at path.
func (s *TagService) Details(path string) (meta.Details, error) {
	return meta.ReadDetails(path)
}

// Save writes the changed fields (see meta.EditableFields; an empty value
// removes the tag) to the file at path, then updates the queue and, in the
// background, the library.
func (s *TagService) Save(path string, changed map[string]string) error {
	if err := meta.WriteTags(path, changed); err != nil {
		return err
	}
	if s.ps != nil {
		RetagQueue(s.ps, path)
	}
	// The watcher would notice the write too, but only after its debounce.
	// Not waited for: re-indexing waits for any library scan to finish.
	if s.libs != nil && s.libs.lib != nil {
		go func() {
			if err := s.libs.lib.UpdateFiles(s.libs.ctx, []string{path}); err != nil {
				slog.Warn("re-index after tag edit", "path", path, "err", err)
			} else {
				s.libs.changed()
			}
		}()
	}
	return nil
}
