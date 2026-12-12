package tools

import (
	"encoding/json"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const (
	NameWebSearch      = "web_search"
	NameWebFetch       = "web_fetch"
	NameCreateArtifact = "create_artifact"
	NameUpdateArtifact = "update_artifact"
	NameLoadSkill      = "load_skill"
	NameReadSkillFile  = "read_skill_file"
	NameRunCommand     = "run_command"
)

var defaultApprovalModes = map[string]domain.ApprovalMode{
	NameWebSearch:      domain.ApprovalAuto,
	NameWebFetch:       domain.ApprovalAuto,
	NameCreateArtifact: domain.ApprovalAuto,
	NameUpdateArtifact: domain.ApprovalAuto,
	NameLoadSkill:      domain.ApprovalAuto,
	NameReadSkillFile:  domain.ApprovalAuto,
	NameRunCommand:     domain.ApprovalAsk,
}

func DefaultApprovalMode(toolName string) domain.ApprovalMode {
	if mode, ok := defaultApprovalModes[toolName]; ok {
		return mode
	}
	return domain.ApprovalAsk
}

func NeedsApproval(
	toolName string,
	input json.RawMessage,
	policies map[string]domain.ApprovalMode,
	sessionAllowed map[string]bool,
) bool {
	if toolName == NameRunCommand && commandRequestsNetwork(input) {
		return true
	}

	mode := DefaultApprovalMode(toolName)
	if custom, ok := policies[toolName]; ok && custom.Valid() {
		mode = custom
	}
	if mode == domain.ApprovalAuto {
		return false
	}
	return !sessionAllowed[toolName]
}

func commandRequestsNetwork(input json.RawMessage) bool {
	if len(input) == 0 {
		return false
	}
	var payload struct {
		Network bool `json:"network"`
	}
	if err := json.Unmarshal(input, &payload); err != nil {
		return false
	}
	return payload.Network
}
