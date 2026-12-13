package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/egoist/mygo"
)

type SkillListResponse struct {
	Skills       []domain.Skill    `json:"skills"`
	Conflicts    []skills.Conflict `json:"conflicts"`
	LinkedDirs   []string          `json:"linkedDirs"`
	InstalledDir string            `json:"installedDir"`
}

type SkillService struct {
	rt *Runtime
}

func (s *SkillService) List(ctx context.Context) (SkillListResponse, error) {
	snap := s.rt.skills.Snapshot()
	settings, err := s.rt.store.GetAppSettings(ctx)
	if err != nil {
		return SkillListResponse{}, err
	}
	list := snap.Skills
	if list == nil {
		list = []domain.Skill{}
	}
	conflicts := snap.Conflicts
	if conflicts == nil {
		conflicts = []skills.Conflict{}
	}
	linked := settings.LinkedSkillDirs
	if linked == nil {
		linked = []string{}
	}
	return SkillListResponse{
		Skills:       list,
		Conflicts:    conflicts,
		LinkedDirs:   linked,
		InstalledDir: s.rt.installedDir,
	}, nil
}

func (s *SkillService) SetEnabled(ctx context.Context, dir string, enabled bool) error {
	cleaned, err := cleanAbsolutePath(dir)
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	if err := s.rt.store.SetSkillState(ctx, cleaned, enabled); err != nil {
		return err
	}
	if _, err := s.rt.rescanSkills(ctx); err != nil {
		return err
	}
	s.rt.broadcastSkillsChanged()
	return nil
}

func (s *SkillService) PreviewInstall(path string) (skills.InstallPreview, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return skills.InstallPreview{}, errors.New("skill: source path is required")
	}
	return skills.PreviewInstall(trimmed)
}

func (s *SkillService) Install(ctx context.Context, path string) (domain.Skill, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return domain.Skill{}, errors.New("skill: source path is required")
	}
	installed, err := skills.Install(trimmed, s.rt.installedDir)
	if err != nil {
		return domain.Skill{}, err
	}
	if _, err := s.rt.rescanSkills(ctx); err != nil {
		return domain.Skill{}, err
	}
	s.rt.broadcastSkillsChanged()
	return installed, nil
}

func (s *SkillService) Uninstall(ctx context.Context, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("skill: name is required")
	}
	sk, ok := s.rt.skills.Get(domain.SkillName(trimmed))
	if !ok {
		return fmt.Errorf("skill: %q not found", trimmed)
	}
	if sk.Source != domain.SkillSourceInstalled {
		return fmt.Errorf("skill: cannot uninstall linked skill %q; remove its linked folder instead", trimmed)
	}
	if err := s.rt.trashItem(sk.Dir); err != nil {
		return fmt.Errorf("skill: move %q to trash: %w", trimmed, err)
	}
	if _, err := s.rt.rescanSkills(ctx); err != nil {
		return err
	}
	s.rt.broadcastSkillsChanged()
	return nil
}

func (s *SkillService) AddFolder(ctx context.Context, dir string) error {
	cleaned, err := cleanAbsolutePath(dir)
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return fmt.Errorf("skill: folder %q: %w", cleaned, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("skill: %q is not a directory", cleaned)
	}

	settings, err := s.rt.store.GetAppSettings(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(settings.LinkedSkillDirs, cleaned) {
		settings.LinkedSkillDirs = append(settings.LinkedSkillDirs, cleaned)
		if err := s.rt.store.SaveAppSettings(ctx, settings); err != nil {
			return err
		}
	}
	s.rt.skills.SetLinkedDirs(settings.LinkedSkillDirs)
	if _, err := s.rt.rescanSkills(ctx); err != nil {
		return err
	}
	_ = s.rt.syncSkillWatchers(ctx)
	s.rt.broadcastSkillsChanged()
	return nil
}

func (s *SkillService) RemoveFolder(ctx context.Context, dir string) error {
	cleaned, err := cleanAbsolutePath(dir)
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	settings, err := s.rt.store.GetAppSettings(ctx)
	if err != nil {
		return err
	}
	updated := make([]string, 0, len(settings.LinkedSkillDirs))
	for _, existing := range settings.LinkedSkillDirs {
		if filepath.Clean(existing) != cleaned {
			updated = append(updated, existing)
		}
	}
	settings.LinkedSkillDirs = updated
	if err := s.rt.store.SaveAppSettings(ctx, settings); err != nil {
		return err
	}
	s.rt.skills.SetLinkedDirs(settings.LinkedSkillDirs)
	if _, err := s.rt.rescanSkills(ctx); err != nil {
		return err
	}
	_ = s.rt.syncSkillWatchers(ctx)
	s.rt.broadcastSkillsChanged()
	return nil
}

func (s *SkillService) PickFolder(ctx context.Context) (string, error) {
	return s.rt.pickFolder(mygo.CallerWindow(ctx))
}

func (s *SkillService) PickInstallSource(ctx context.Context) (string, error) {
	return s.rt.pickSkillSource(mygo.CallerWindow(ctx))
}

func (s *SkillService) DetectFolders() []string {
	found := skills.DetectLinkedFolders(s.rt.homeDir)
	if found == nil {
		return []string{}
	}
	return found
}

func (s *SkillService) Reveal(dir string) error {
	cleaned, err := cleanAbsolutePath(dir)
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	if _, err := os.Stat(cleaned); err != nil {
		return fmt.Errorf("skill: path %q: %w", cleaned, err)
	}
	s.rt.showItemInFolder(cleaned)
	return nil
}

func cleanAbsolutePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("path is required")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", errors.New("invalid path")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}
