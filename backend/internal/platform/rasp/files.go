package rasp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// OpenRegular opens an already authorized file. Keep the caller's existing
// path checks in all modes. In block mode only the descriptor opened through
// the confined root is returned; the caller must not reopen it by path.
func (g *Guard) OpenRegular(ctx context.Context, base, target string) (*os.File, error) {
	return g.openRegular(ctx, base, "", target)
}

// OpenPageImage confines the open to one real per-page directory. Resolving
// only against the common pages directory would allow links across pages with
// different visibility. The fallback path has already passed the application
// image policy and is used only in off and audit mode.
func (g *Guard) OpenPageImage(ctx context.Context, pages, slug, target string) (*os.File, error) {
	return g.openRegular(ctx, pages, slug, target)
}

func (g *Guard) openRegular(ctx context.Context, base, child, target string) (*os.File, error) {
	if g == nil {
		return os.Open(target)
	}
	f, risk, err := confinedFile(base, child, target)
	if risk != noMatch {
		if denied := g.match(ctx, risk, "open"); denied != nil {
			return nil, denied
		}
	}
	if g.mode == Audit && f == nil && !errors.Is(err, os.ErrNotExist) {
		// A confined directory lookup may need additional permissions. In
		// observe-only mode fall back to the caller's authorized open.
		return os.Open(target)
	}
	return f, err
}

func confinedFile(base, child, target string) (*os.File, rule, error) {
	dir, err := os.Lstat(base)
	if err != nil {
		return nil, noMatch, err
	}
	if !dir.IsDir() {
		return nil, fileBoundary, nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, noMatch, err
	}
	defer func() { _ = root.Close() }()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(dir, opened) {
		return nil, fileBoundary, nil
	}
	if child != "" {
		if filepath.Base(child) != child || !filepath.IsLocal(child) || child == "." {
			return nil, fileBoundary, nil
		}
		info, err := root.Lstat(child)
		if err != nil {
			return nil, noMatch, err
		}
		if !info.IsDir() {
			return nil, fileBoundary, nil
		}
		sub, err := root.OpenRoot(child)
		if err != nil {
			return nil, fileBoundary, nil
		}
		defer func() { _ = sub.Close() }()
		opened, err := sub.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			return nil, fileBoundary, nil
		}
		return openInRoot(sub, filepath.Join(base, child), target)
	}
	return openInRoot(root, base, target)
}

func openInRoot(root *os.Root, base, target string) (*os.File, rule, error) {
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fileBoundary, nil
	}
	info, err := root.Lstat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return nil, noMatch, err
		}
		return nil, fileBoundary, nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fileBoundary, nil
	}
	if !info.Mode().IsRegular() {
		return nil, fileType, nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, noMatch, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
		_ = f.Close()
		return nil, fileBoundary, nil
	}
	return f, noMatch, nil
}

// RejectedPath records an existing application denial without converting it
// to an allow decision in audit mode.
func (g *Guard) RejectedPath(ctx context.Context) {
	if g != nil {
		_ = g.match(ctx, fileBoundary, "path")
	}
}

func (g *Guard) CheckArchiveEntry(ctx context.Context, name string, link bool) error {
	if g == nil {
		return nil
	}
	if link || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:\x00") ||
		strings.Contains("/"+name+"/", "/../") {
		return g.match(ctx, archiveEntry, "extract")
	}
	return nil
}
