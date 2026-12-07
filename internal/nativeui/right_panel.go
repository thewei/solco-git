package nativeui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/thewei/solco-git/internal/preview"
	"github.com/thewei/solco-gitkit/filesview"
	"sync"
	"sync/atomic"
)

type rightPanelState struct {
	// Active Files explorer data, fenced by the repository's directory.
	expandedDirs     map[string]bool
	cachedDirEntries map[string][]filesview.Entry
	loadingDirs      map[string]bool
	dirErrors        map[string]string
	currentRoot      string
	selectedFilePath string
	// located is a file the tree points at without having opened it (⌘↵ in
	// quick open): it wears the selection face and locateScroll brings it into
	// view once. Opening any file clears it.
	located, locateScroll string
	// locateFlash is the located row for a moment after ⌘↵ (gitFlashFor, the
	// same flash a located commit gets), so the eye finds where it landed.
	locateFlash string
	filesGen    atomic.Uint64

	// Ignore state (FILES-01): the merged fixed-name + git set applies per
	// root; showIgnored reveals everything the rules hide.
	showIgnored bool
	ignoredRoot string
	ignoredSet  *filesview.IgnoreSet

	// Preview tiers (FILES-09, native first since 2026-11-08): text, code,
	// Markdown and SVG source show in the framework's code editor, Markdown
	// under markdownRenderCap also as formatted text and an SVG under
	// svgRenderCap also as the drawing, common images as a native bitmap; only
	// AVIF and ICO ride a few hundred bytes of WebView page (webImage). nativePreviewPath is the selection the state below belongs
	// to; previewSize is its stat'd size for the viewer bar and previewPlanned
	// the path whose tier plan has landed; previewSource is the sticky
	// Rendered|Image / Source choice. nativeMarkdown (or nativeSVG) and
	// nativeCode come from one read, so the choice flips without touching the
	// disk; previewNote says why a file under its cap has only the source.
	previewSize        int64
	previewPlanned     string
	previewSource      bool
	previewNote        string
	nativePreviewPath  string
	nativeText         *filesview.Preview
	nativeCode         *editor.State
	nativeMarkdown     *markdownPreview
	nativeSVG          *ui.SVG
	nativeTextLoading  bool
	nativeTextFailed   string
	nativeImage        *ui.Bitmap
	webImage           bool
	nativeImageLoading bool
	nativeImageFailed  string

	// reveal is the line a search hit asked the code view to show: applied
	// when that file's text lands, or at once when it is already open.
	reveal *filesReveal

	filesList   ui.ListState
	changedList ui.ListState
}

func defaultRightPanelState() rightPanelState {
	return rightPanelState{
		expandedDirs:     make(map[string]bool),
		cachedDirEntries: make(map[string][]filesview.Entry),
		loadingDirs:      make(map[string]bool),
		dirErrors:        make(map[string]string),
		ignoredSet:       filesview.NewIgnoreSet(nil),
	}
}

// syncRightPanelRoot updates the Files explorer's snapshot fence only.
// Despite the compatibility name this never opens a right panel.
func (s *Shell) syncRightPanelRoot() {
	root := s.selectedTabCWD()
	if root == s.rightPanel.currentRoot {
		return
	}
	s.rightPanel.currentRoot = root
	s.rightPanel.filesGen.Add(1)
	s.rightPanel.selectedFilePath = ""
	s.rightPanel.expandedDirs = make(map[string]bool)
	s.rightPanel.cachedDirEntries = make(map[string][]filesview.Entry)
	s.rightPanel.loadingDirs = make(map[string]bool)
	s.rightPanel.dirErrors = make(map[string]string)
	s.rightPanel.ignoredRoot = ""
	s.rightPanel.ignoredSet = filesview.NewIgnoreSet(nil)
	s.filesSearchReset()
	s.closeStaticPreview()
	s.clearNativeFilesPreview()
}

// previewManager owns persistent preview window controllers keyed by target
// (GWB-007): one controller per URL key, reused and focused, never leaked
// per click. The loopback-only boundary stays in the preview package.
type previewManager struct {
	mu          sync.Mutex
	controllers map[string]*preview.WindowController
	// report surfaces external-open failures in the shell's bounded
	// status toast; set by the Shell after construction.
	report func(string)
}

func newPreviewManager() *previewManager {
	return &previewManager{controllers: map[string]*preview.WindowController{}}
}

// openLocalPreviewURL reuses or creates the persistent controller for the
// target and focuses its window.
func (s *Shell) openLocalPreviewURL(targetURL string) {
	controller := s.previews.controllerFor(targetURL)
	if _, err := controller.OpenPreviewWindow(targetURL); err != nil {
		s.status = tNow("Preview window unavailable")
		return
	}
	s.status = tNowf("Opened preview: {0}", targetURL)
}

func (m *previewManager) controllerFor(targetURL string) *preview.WindowController {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.controllers[targetURL]; c != nil {
		return c
	}
	c := preview.NewWindowController(preview.WithOpenExternal(func(url string) error {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			// The toast reaches the main window on its next frame; the
			// operation log line (preview package) carries the shape.
			if m.report != nil {
				m.report("Could not open " + url)
			}
			return err
		}
		return nil
	}))
	m.controllers[targetURL] = c
	return c
}

// CloseAll closes every preview window managed for this repository.
func (m *previewManager) CloseAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	controllers := m.controllers
	m.controllers = map[string]*preview.WindowController{}
	m.mu.Unlock()
	for _, c := range controllers {
		if c != nil {
			c.Close()
		}
	}
}
