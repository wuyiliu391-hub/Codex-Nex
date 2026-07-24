package hooks

// HookSource indicates where a hook configuration originated from.
type HookSource string

const (
	HookSourceSystem               HookSource = "system"
	HookSourceUser                 HookSource = "user"
	HookSourceProject              HookSource = "project"
	HookSourceMdm                  HookSource = "mdm"
	HookSourceSessionFlags         HookSource = "session_flags"
	HookSourcePlugin               HookSource = "plugin"
	HookSourceCloudRequirements    HookSource = "cloud_requirements"
	HookSourceCloudManagedConfig   HookSource = "cloud_managed_config"
	HookSourceLegacyManagedConfig  HookSource = "legacy_managed_config_file"
	HookSourceLegacyManagedMdm     HookSource = "legacy_managed_config_mdm"
	HookSourceUnknown              HookSource = "unknown"
)

// MatchHandlerType indicates the type of handler implementation.
type HookHandlerType string

const (
	CommandHandler HookHandlerType = "command"
	PromptHandler  HookHandlerType = "prompt"
	AgentHandler   HookHandlerType = "agent"
)
