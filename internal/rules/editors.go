package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"editor.extensions", "Editor extension leftovers", model.CatEditor, detectEditorExtensions})
	register(funcRule{"editor.caches", "Editor caches", model.CatEditor, detectEditorCaches})
}

type editorRoot struct {
	name  string
	dir   string
	cache string
}

func editorRoots(c *Ctx) []editorRoot {
	return []editorRoot{
		{name: "VS Code", dir: c.HomePath(".vscode", "extensions"), cache: c.HomePath("Library", "Application Support", "Code")},
		{name: "Cursor", dir: c.HomePath(".cursor", "extensions"), cache: c.HomePath("Library", "Application Support", "Cursor")},
		{name: "Windsurf", dir: c.HomePath(".windsurf", "extensions"), cache: c.HomePath("Library", "Application Support", "Windsurf")},
	}
}

var versionSuffix = regexp.MustCompile(`^(.*)-v?\d[^-]*(?:-[^-]*)*$`)

func detectEditorExtensions(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, er := range editorRoots(c) {
		entries, err := os.ReadDir(er.dir)
		if err != nil {
			continue
		}
		// 1. anything the editor itself marked obsolete
		obsolete := readObsolete(filepath.Join(er.dir, ".obsolete"))
		for name := range obsolete {
			p := filepath.Join(er.dir, name)
			if _, err := os.Stat(p); err != nil {
				continue
			}
			out = append(out, T("editor.extensions", model.CatEditor, model.PlatNone, model.RiskSafe, model.ActionDelete, p,
				er.name+" obsolete extension", "Marked obsolete by the editor; it already loads a newer version", "reinstall the extension if it misbehaves"))
		}
		// 2. multi-version families the editor did not clean up
		families := map[string][]string{}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			base := familyOf(e.Name())
			families[base] = append(families[base], e.Name())
		}
		for _, versions := range families {
			if len(versions) < 2 {
				continue
			}
			sortVersions(versions)
			for _, old := range versions[:len(versions)-1] {
				p := filepath.Join(er.dir, old)
				if obsolete[old] {
					continue // already reported
				}
				out = append(out, T("editor.extensions", model.CatEditor, model.PlatNone, model.RiskSafe, model.ActionDelete, p,
					er.name+" "+familyOf(old)+" (old version)", "Only the newest version of an extension is loaded", "reinstall the extension if it misbehaves"))
			}
		}
	}
	return out, nil
}

func detectEditorCaches(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, er := range editorRoots(c) {
		for _, sub := range []string{"Cache", "CachedData", "GPUCache", "Code Cache"} {
			p := filepath.Join(er.cache, sub)
			out = c.Fixed(out, "editor.caches", er.name+" "+sub, model.CatEditor, model.PlatNone, model.RiskSafe, model.ActionDelete,
				p, "Editor cache; rebuilt on next launch", "restart the editor")
		}
	}
	return out, nil
}

func readObsolete(path string) map[string]bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

// familyOf strips a version suffix: "openai.chatgpt-26.917.62051-darwin-arm64"
// becomes "openai.chatgpt". A name without a publisher dot is left alone: it
// cannot be split safely, so we prefer pruning less.
func familyOf(name string) string {
	m := versionSuffix.FindStringSubmatch(name)
	if m == nil {
		return name
	}
	head := m[1]
	if !strings.Contains(head, ".") {
		return name
	}
	return head
}

func sortVersions(names []string) {
	// Reuse the natural version comparator via a tiny insertion sort; the
	// slices are at most a few dozen entries.
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && compareVersions(names[j-1], names[j]) > 0; j-- {
			names[j-1], names[j] = names[j], names[j-1]
		}
	}
}
