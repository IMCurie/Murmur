package app

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/egoist/mygo"
)

type AttachmentService struct {
	rt *Runtime
}

func (s *AttachmentService) AddFiles(ctx context.Context, paths []string) ([]domain.FilePart, error) {
	if len(paths) == 0 {
		return []domain.FilePart{}, nil
	}
	out := make([]domain.FilePart, 0, len(paths))
	for _, p := range paths {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return nil, errors.New("attachment: empty file path")
		}
		part, err := s.rt.attach.PutFile(ctx, trimmed, "")
		if err != nil {
			return nil, err
		}
		out = append(out, part)
	}
	return out, nil
}

func (s *AttachmentService) PickFiles(ctx context.Context) ([]domain.FilePart, error) {
	paths, err := s.rt.pickFiles(mygo.CallerWindow(ctx))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return []domain.FilePart{}, nil
	}
	return s.AddFiles(ctx, paths)
}

func (s *AttachmentService) ReadDataURL(attachmentURL string) (string, error) {
	hash, err := attach.ParseURL(strings.TrimSpace(attachmentURL))
	if err != nil {
		return "", err
	}
	data, err := s.rt.attach.Read(hash)
	if err != nil {
		return "", err
	}
	mediaType := "application/octet-stream"
	if len(data) > 0 {
		detected := http.DetectContentType(data)
		if parsed, _, err := mime.ParseMediaType(detected); err == nil && parsed != "" {
			mediaType = parsed
		} else if detected != "" {
			mediaType = detected
		}
	}
	return fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(data)), nil
}
