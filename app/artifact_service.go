package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

type ArtifactDetail struct {
	Artifact domain.Artifact        `json:"artifact"`
	Version  domain.ArtifactVersion `json:"version"`
}

type ArtifactService struct {
	rt *Runtime
}

func (s *ArtifactService) Get(ctx context.Context, id string, version int) (ArtifactDetail, error) {
	aid, err := domain.ParseArtifactID(strings.TrimSpace(id))
	if err != nil {
		return ArtifactDetail{}, err
	}
	if version < 0 {
		return ArtifactDetail{}, fmt.Errorf("artifact: invalid version %d", version)
	}
	art, ver, err := s.rt.store.GetArtifact(ctx, aid, version)
	if err != nil {
		return ArtifactDetail{}, err
	}
	return ArtifactDetail{
		Artifact: art,
		Version:  ver,
	}, nil
}

func (s *ArtifactService) ListVersions(ctx context.Context, id string) ([]domain.ArtifactVersion, error) {
	aid, err := domain.ParseArtifactID(strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	versions, err := s.rt.store.ListArtifactVersions(ctx, aid)
	if err != nil {
		return nil, err
	}
	if versions == nil {
		return []domain.ArtifactVersion{}, nil
	}
	return versions, nil
}

func (s *ArtifactService) ListByConversation(ctx context.Context, conversationID string) ([]domain.Artifact, error) {
	cid, err := domain.ParseConversationID(strings.TrimSpace(conversationID))
	if err != nil {
		return nil, err
	}
	items, err := s.rt.store.ListConversationArtifacts(ctx, cid)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Artifact{}, nil
	}
	return items, nil
}
