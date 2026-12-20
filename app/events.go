package app

import "github.com/egoist/mygo"

type ConversationChangedEvent struct {
	ConversationID string `json:"conversationId"`
	Deleted        bool   `json:"deleted,omitempty"`
}

type RunStateEvent struct {
	ConversationID string `json:"conversationId"`
	State          string `json:"state"`
}

type MCPStatusEvent struct {
	ServerID  string `json:"serverId"`
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
	ToolCount int    `json:"toolCount"`
}

type ModelsChangedEvent struct {
	ProviderID string `json:"providerId"`
}

type SkillsChangedEvent struct{}

// SettingsChangedEvent tells every window that the app settings were saved,
// so one window picks up what another changed.
type SettingsChangedEvent struct{}

type UpdateAvailableEvent struct {
	Version string `json:"version"`
}

type UIActionEvent struct {
	Action         string `json:"action"`
	ConversationID string `json:"conversationId,omitempty"`
}

var (
	EventConversationChanged = mygo.NewEvent[ConversationChangedEvent]("conversation.changed")
	EventRunState            = mygo.NewEvent[RunStateEvent]("run.state")
	EventMCPStatus           = mygo.NewEvent[MCPStatusEvent]("mcp.status")
	EventModelsChanged       = mygo.NewEvent[ModelsChangedEvent]("models.changed")
	EventSkillsChanged       = mygo.NewEvent[SkillsChangedEvent]("skills.changed")
	EventSettingsChanged     = mygo.NewEvent[SettingsChangedEvent]("settings.changed")
	EventUpdateAvailable     = mygo.NewEvent[UpdateAvailableEvent]("update.available")
	EventUIAction            = mygo.NewEvent[UIActionEvent]("ui.action")
)
