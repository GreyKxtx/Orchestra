package core

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/backlog"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// recordSource names what a project protects besides the records every project
// has (plan.BuiltinRecords): a place that depends on the settings, a value in a
// file. A value of the settings file is given under settingsFile, wherever the
// file is.
type recordSource func(root string, cfg *config.ProjectConfig) ([]plan.Record, []plan.OwnedValue)

var recordSources = []recordSource{backlogRecords, rootRecords}

const settingsFile = ".orchestra.yml"

// ProjectRecords is the list of what only its own tool changes in the project
// at root with the settings cfg of the file configPath. Where the tasks are is
// read from the disk: another window may have moved them since cfg was loaded.
func ProjectRecords(root, configPath string, cfg *config.ProjectConfig) plan.Records {
	view := *cfg
	if now, err := config.ReadBacklog(configPath); err == nil {
		view.Backlog = now
	}
	records := plan.BuiltinRecords()
	for _, source := range recordSources {
		records = records.With(source(root, &view))
	}
	// project_root may be another folder than the one the settings are in.
	at, err := filepath.Rel(root, configPath)
	if err != nil || !filepath.IsLocal(at) || filepath.ToSlash(at) == settingsFile {
		return records
	}
	for _, source := range recordSources {
		_, values := source(root, &view)
		for _, v := range values {
			if v.File == settingsFile {
				v.File = filepath.ToSlash(at)
				records = records.With(nil, []plan.OwnedValue{v})
			}
		}
	}
	return records
}

// refreshRecords gives the tools the list as it is now. It is called when the
// core is made, whenever the settings change, before every turn and before an
// edit is written to the disk; a turn that is running meets the new list with
// its next call.
func (c *Core) refreshRecords() {
	c = c.pinned()
	if c == nil || c.tools == nil || c.cfg == nil {
		return
	}
	// The one that reads last is the one that sets last.
	c.recordsMu.Lock()
	defer c.recordsMu.Unlock()
	c.tools.SetRecords(ProjectRecords(c.tools.WorkspaceRoot(), c.configFilePath(), c.cfg))
}

// rootRecords protects what says which folder the project is: every record is
// found from there.
func rootRecords(string, *config.ProjectConfig) ([]plan.Record, []plan.OwnedValue) {
	return nil, []plan.OwnedValue{{File: settingsFile, Key: []string{"project_root"},
		Route: "the user says which folder the project is, by editing the file by hand"}}
}

// backlogRecords protects the files with a task's name in the chosen folder,
// there yet or not, and the choice itself. Anything else in the folder may be
// the project's own.
func backlogRecords(root string, cfg *config.ProjectConfig) ([]plan.Record, []plan.OwnedValue) {
	values := []plan.OwnedValue{{File: settingsFile, Key: []string{"backlog"},
		Route: "the user chooses in Orchestra where the project's tasks are kept"}}
	dir, err := backlog.CheckDir(root, cfg.Backlog.Dir)
	if err != nil {
		// Refused as things are now. What stands in the way may go, so the
		// names are kept all the same.
		dir = path.Clean(strings.ReplaceAll(strings.TrimSpace(cfg.Backlog.Dir), `\`, "/"))
	}
	if cfg.Backlog.Dir == "" || dir == "." || !filepath.IsLocal(filepath.FromSlash(dir)) {
		return nil, values
	}
	// Where everything is a record already, a list of names would allow more.
	if _, whole := plan.BuiltinRecords().Owns(dir); whole {
		return nil, values
	}
	return []plan.Record{{Path: dir, Dir: true, Match: backlog.IsTaskFileName,
		Route: "it is one of the project's tasks, and only the backlog tool changes it"}}, values
}

// backlogPlace is what the settings on the disk say about the project's tasks.
type backlogPlace struct {
	Dir    string // where they are: the chosen folder, or backlog.LocalDir
	Chosen bool   // the person has chosen a place, a usable one or not
	Prefix string
	BadDir error // why the chosen folder is not used
}

// backlogPlace reads the settings anew; the error is of settings that cannot be
// read, for then nobody knows where the tasks are.
func (c *Core) backlogPlace() (backlogPlace, error) {
	set, err := config.ReadBacklog(c.configFilePath())
	if err != nil {
		return backlogPlace{}, err
	}
	p := backlogPlace{Dir: backlog.LocalDir, Chosen: set.Dir != "", Prefix: set.Prefix}
	if p.Chosen {
		dir, err := backlog.CheckDir(c.tools.WorkspaceRoot(), set.Dir)
		if err != nil {
			p.BadDir = err
		} else {
			p.Dir = dir
		}
	}
	return p, nil
}

// backlogStore is the store of the project's tasks with the settings of this
// moment. It holds nothing open: take a new one for each request, so that a
// prefix chosen meanwhile counts.
func (c *Core) backlogStore() *backlog.Store {
	prefix := c.pinned().cfg.Backlog.Prefix
	if p, err := c.backlogPlace(); err == nil {
		prefix = p.Prefix
	}
	root := c.tools.WorkspaceRoot()
	// Without a memory every method of the store is backlog.ErrNoMemory;
	// backlogMemory says why there is none.
	memory, _ := backlogMemory(root)
	return backlog.Open(backlog.Options{
		Root: root,
		Dir: func() (string, error) {
			p, err := c.backlogPlace()
			return p.Dir, err
		},
		Prefix: prefix,
		Memory: memory,
	})
}

var errMemoryInProject = errors.New("the project holds the user's own Orchestra folder, so nothing outside of it can vouch for its tasks")

// backlogMemory is the file with what this computer remembers of the tasks of
// the project at root: the user's own, one for a project, under the name its
// folder really has (as workspace trust keeps its records). One that lies in
// the project by any name is refused: the project's files would vouch for the
// project's tasks.
func backlogMemory(root string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("the memory of the project's tasks: %w", err)
	}
	if root, err = filepath.Abs(root); err != nil {
		return "", err
	}
	realRoot, err := fsutil.RealPath(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(realRoot))
	file, err := filepath.Abs(filepath.Join(home, ".orchestra", "backlog", hex.EncodeToString(sum[:16])+".json"))
	if err != nil {
		return "", err
	}
	realFile, err := toolpath.RealTarget(file)
	if err != nil {
		return "", err
	}
	for _, r := range []string{root, realRoot} {
		if toolpath.IsWithinRoot(r, file) || toolpath.IsWithinRoot(r, realFile) {
			return "", errMemoryInProject
		}
	}
	return file, nil
}
