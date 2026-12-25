package app

import (
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/skills"
)

// TrustStatus is what the person is told of the trust in the project at
// configPath (config.TrustReport), the project's skills included: a skill may
// name the provider or the model it runs on.
func TrustStatus(configPath string) (config.WorkspaceTrust, error) {
	root := filepath.Dir(configPath)
	var files []config.FileHelper
	// Skills that do not read do not run either, so nothing of them is held.
	found, _ := skills.Discover(root)
	for _, s := range found {
		if SkillNamedBy(s) == config.ByPerson || strings.TrimSpace(s.Provider+s.Model) == "" {
			continue
		}
		file := s.Source
		if rel, err := filepath.Rel(root, file); err == nil {
			file = filepath.ToSlash(rel)
		}
		files = append(files, config.FileHelper{File: file, Provider: s.Provider})
	}
	return config.TrustReport(configPath, files)
}

// SkillNamedBy is who named the provider and the model of s.
func SkillNamedBy(s *skills.Skill) config.NamedBy {
	if s.Origin == skills.OriginUser || strings.HasPrefix(s.Origin, skills.OriginPack) {
		return config.ByPerson
	}
	return config.ByProject
}
