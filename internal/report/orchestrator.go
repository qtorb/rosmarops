package report

import (
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// The orchestrator rules (BV-264) render one signed sentence each, their
// html.headline key, everywhere a finding has a title: the report, the
// Markdown and AI exports, the space view and the findings window. They have
// no separate «what» or «why» (as computer_use_app_allowed, BV-193), and
// their «when it does not apply» line takes the same parameters.

// IsOrchestratorRule reports the four orchestrator rules.
func IsOrchestratorRule(r string) bool {
	switch r {
	case rules.RuleOrchestratorSkipsApprovals, rules.RuleOrchestratorVulnerableVersion,
		rules.RuleOrchestratorNetworkListen, rules.RuleOrchestratorOpenSignup:
		return true
	}
	return false
}

// IsSubagentRule reports the four Claude Code subagent rules (BV-268). They
// render as the orchestrator rules do: one signed sentence, html.headline.<rule>,
// with a second line when the subagent is in the user's folder.
func IsSubagentRule(r string) bool {
	switch r {
	case rules.RuleSubagentAllTools, rules.RuleSubagentPermissiveMode, rules.RuleSubagentHookCommand, rules.RuleSubagentInlineMCP:
		return true
	}
	return false
}

// IsMCPSupplyRule reports the MCP supply rules (the unpinned launch, the
// project auto-approval and the archived reference server): one signed
// sentence each, and a step of their own.
func IsMCPSupplyRule(r string) bool {
	return r == rules.RuleMCPUnpinnedLaunch || r == rules.RuleMCPProjectAutoApprove || r == rules.RuleMCPArchivedReferenceServer
}

// IsOpenBotRule reports OpenBot Desktop's three rules: one signed sentence
// each, a «What it means» line and a step of their own.
func IsOpenBotRule(r string) bool {
	return r == rules.RuleOpenBotUsageDataOn || r == rules.RuleOpenBotBrowserLink || r == rules.RuleOpenBotHostCommandsAllowed
}

// IsOpenCodeBrowserRule reports opencode_browser_available: one signed
// sentence, a «What it means» line and a step of its own, none with
// parameters.
func IsOpenCodeBrowserRule(r string) bool { return r == rules.RuleOpenCodeBrowserAvailable }

// IsMakerComponentRule reports maker_component_present: one signed sentence
// with the installed {version}, a «What it means» line, a step of its own
// and a line with its sources.
func IsMakerComponentRule(r string) bool { return r == rules.RuleMakerComponentPresent }

// IsSentenceRule reports the rules whose one signed sentence is their title
// everywhere: the orchestrator, the subagent, the MCP and OpenBot's rules.
func IsSentenceRule(r string) bool {
	return IsOrchestratorRule(r) || IsSubagentRule(r) || IsMCPSupplyRule(r) || IsOpenBotRule(r) || r == rules.RuleMCPSharedMemory || IsOpenCodeBrowserRule(r) || IsMakerComponentRule(r)
}

// memoryServerNames are the display names of the memory servers of the
// closed list, product names.
var memoryServerNames = map[string]string{
	graph.MemoryServerMCPMemory: "Memory", graph.MemoryServerBasicMemory: "Basic Memory",
	graph.MemoryServerQdrant: "Qdrant", graph.MemoryServerNeo4j: "Neo4j Memory",
	graph.MemoryServerOpenMemory: "OpenMemory", graph.MemoryServerSupermemory: "Supermemory",
	graph.MemoryServerZep: "Zep",
}

// sentenceParams are orchestratorParams with, for mcp_shared_memory, its
// {agents}: every agent that shares the memory, joined in the page's language;
// and for home_folder_trusted, its {folder} label in the page's language.
func sentenceParams(cat catalog.Catalog, f rules.Finding) map[string]string {
	p := orchestratorParams(f)
	if IsHomeFolderRule(f.Rule) {
		p["folder"] = folderLabel(cat, f.Params.Scope)
	}
	if f.Rule == rules.RuleMCPSharedMemory {
		p["agents"] = listNames(cat, rules.SharedMemoryAgents(f))
	}
	return p
}

// IsWalletRule reports wallet_reachable. In the HTML report, the
// space view and the findings window it renders as the sentence rules do:
// html.headline as its title, html.meaning and html.fix; the Markdown keeps
// its finding.* title, what and why.
func IsWalletRule(r string) bool { return r == rules.RuleWalletReachable }

// IsHomeFolderRule reports home_folder_trusted. It renders as
// wallet_reachable does: html.headline as its title, html.meaning and
// html.fix in the HTML report, the finding.* texts in the Markdown, and one
// row per folder for every agent that trusts it.
func IsHomeFolderRule(r string) bool { return r == rules.RuleHomeFolderTrusted }

// isFolderRowRule reports the rules whose agents share a row per folder:
// wallet_reachable and home_folder_trusted.
func isFolderRowRule(r string) bool { return IsWalletRule(r) || IsHomeFolderRule(r) }

// IsTeamRepoRule reports team_repo_agent_file_uncommitted. It renders as
// home_folder_trusted does: html.headline as its title, html.meaning and
// html.fix in the HTML report, the finding.* texts in the Markdown. Its
// subject is a clone, so it has a row of its own.
func IsTeamRepoRule(r string) bool { return r == rules.RuleTeamRepoAgentFileUncommitted }

// isHeadlineTitleRule reports the rules whose signed html.headline sentence
// is their title in the HTML report and the space view.
func isHeadlineTitleRule(r string) bool {
	return IsSentenceRule(r) || isFolderRowRule(r) || IsTeamRepoRule(r)
}

// teamRepoParams are team_repo_agent_file_uncommitted's {remote}, {count}
// and {files}. The remote is already clean (a closed character set); the
// file paths come from the repository, so they are sanitized.
func teamRepoParams(f rules.Finding) map[string]string {
	files := make([]string, 0, len(f.Params.Files))
	for _, x := range f.Params.Files {
		files = append(files, untrusted.PlainText(x))
	}
	return map[string]string{
		"remote": f.Params.Remote, "count": strconv.Itoa(f.Params.Count), "files": strings.Join(files, ", "),
	}
}

// multiKey is the sentence of a folder row of two agents or more: Spanish
// needs the verb in the plural.
func multiKey(rule string) string { return "html.headline." + rule + ".multi" }

// homeFolderMultiKey is home_folder_trusted's sentence for two agents or more.
const homeFolderMultiKey = "html.headline." + rules.RuleHomeFolderTrusted + ".multi"

// FolderKeys are the catalog labels of home_folder_trusted's {folder}, in
// the page's language.
var FolderKeys = []string{"folder." + knownfolders.Home, "folder." + knownfolders.Downloads, "folder." + knownfolders.Desktop}

// folderLabel is home_folder_trusted's {folder}: the label of its folder
// code; the code itself for one with no label.
func folderLabel(cat catalog.Catalog, code string) string {
	if k := "folder." + code; cat.Has(k) {
		return cat.Text(k, nil)
	}
	return code
}

// walletMultiKey is wallet_reachable's sentence for a row of two agents or
// more: Spanish needs the verb in the plural.
const walletMultiKey = "html.headline." + rules.RuleWalletReachable + ".multi"

// walletNames are the display names of the wallets, product names.
var walletNames = map[string]string{
	agentdirs.WalletBitcoinCore: "Bitcoin Core", agentdirs.WalletGeth: "Geth", agentdirs.WalletElectrum: "Electrum",
	agentdirs.WalletSolanaCLI: "Solana CLI", agentdirs.WalletFoundry: "Foundry", agentdirs.WalletHardhat: "Hardhat",
}

// personalAppNames are the display names of the personal-data apps,
// product names.
var personalAppNames = map[string]string{
	agentdirs.AppSignal: "Signal", agentdirs.AppTelegram: "Telegram Desktop", agentdirs.AppSlack: "Slack",
	agentdirs.AppDiscord: "Discord", agentdirs.AppChrome: "Chrome", agentdirs.AppEdge: "Edge", agentdirs.AppBrave: "Brave",
	agentdirs.AppFirefox: "Firefox", agentdirs.AppThunderbird: "Thunderbird", agentdirs.AppOutlook: "Outlook",
}

// homeAppsKey is home_folder_trusted's sentence naming the personal-data
// apps inside the trusted folder.
const homeAppsKey = "html.meaning." + rules.RuleHomeFolderTrusted + ".apps"

// homeAppsText is that sentence, in the page's language, for the HTML
// report and the space view only; "" for another rule or with no app. The
// other outputs (the Markdown, the AI export, the findings window) never
// name the apps.
func homeAppsText(cat catalog.Catalog, f rules.Finding) string {
	if !IsHomeFolderRule(f.Rule) || len(f.Params.Apps) == 0 {
		return ""
	}
	names := make([]string, 0, len(f.Params.Apps))
	for _, a := range f.Params.Apps {
		if n, ok := personalAppNames[a]; ok {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return cat.Text(homeAppsKey, map[string]string{"apps": strings.Join(names, ", ")})
}

// withSentence joins two sentences with a space; either may be empty.
func withSentence(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// walletName is a wallet's display name, its code when it has none.
func walletName(code string) string {
	if n, ok := walletNames[code]; ok {
		return n
	}
	return code
}

// unpinnedExample is the {example} of mcp_unpinned_launch's step: a literal
// version, signed with the text (BV-274).
const unpinnedExample = "1.2.3"

// orchestratorKey is the finding's sentence: html.headline.<rule>, and for a
// version found in npm's cache, its .npm_cache variant.
func orchestratorKey(f rules.Finding) string {
	key := "html.headline." + f.Rule
	if f.Rule == rules.RuleOrchestratorVulnerableVersion && f.Params.Scope == rules.VersionNPMCache {
		key += ".npm_cache"
	}
	return key
}

// orchestratorParams fills the sentences' {orchestrator}, {agent}, {version}
// and {fixed}: the orchestrator is the finding's agent, the launched agent its
// target, and the fixed version comes from Paperclip's knowledge base.
func orchestratorParams(f rules.Finding) map[string]string {
	if f.Rule == rules.RuleMCPSharedMemory {
		// {server} is one of seven fixed names; {agents} needs the catalog
		// (sentenceParams).
		name := memoryServerNames[f.Params.Service]
		if name == "" {
			name = f.Params.Service
		}
		return map[string]string{"agent": f.Params.Agent, "agents": strings.Join(rules.SharedMemoryAgents(f), ", "), "server": name}
	}
	if IsWalletRule(f.Rule) {
		// {wallet} is one of six fixed names.
		return map[string]string{"agent": f.Params.Agent, "wallet": walletName(f.Params.Service)}
	}
	if IsMCPSupplyRule(f.Rule) {
		// BV-274: {server}, {package} and {scope} are read from disk:
		// sanitized. {launcher} is one of six fixed words.
		return map[string]string{
			"agent": f.Params.Agent, "server": untrusted.PlainText(f.Params.Server), "launcher": f.Params.Launcher,
			"package": untrusted.PlainText(f.Params.Package), "example": unpinnedExample, "scope": untrusted.PlainText(f.Params.Scope),
		}
	}
	if IsOpenCodeBrowserRule(f.Rule) {
		return map[string]string{"agent": f.Params.Agent}
	}
	if IsMakerComponentRule(f.Rule) {
		// {version} was checked to be numbers and dots when it was read.
		return map[string]string{"agent": f.Params.Agent, "version": f.Params.Version}
	}
	if IsTeamRepoRule(f.Rule) {
		return teamRepoParams(f)
	}
	if IsHomeFolderRule(f.Rule) {
		// {folder} is a label in the page's language (sentenceParams).
		return map[string]string{"agent": f.Params.Agent, "folder": f.Params.Scope}
	}
	if IsOpenBotRule(f.Rule) {
		// {browser} is one of three fixed names, carried in target_agent.
		return map[string]string{"agent": f.Params.Agent, "browser": f.Params.TargetAgent, "count": strconv.Itoa(f.Params.Count)}
	}
	if IsSubagentRule(f.Rule) {
		// BV-268 (option a): the subagent's name is target_agent, its mode scope.
		return map[string]string{"agent": f.Params.Agent, "subagent": f.Params.TargetAgent, "mode": f.Params.Scope}
	}
	p := map[string]string{"orchestrator": f.Params.Agent, "agent": f.Params.TargetAgent, "version": f.Params.Version}
	if kb, err := knowledge.LoadPaperclip(); err == nil {
		p["fixed"] = kb.FixedVersion.Version
	}
	return p
}

// OrchestratorTitle is an orchestrator or subagent finding's sentence; a
// subagent in the user's folder adds the html.subagent.user_folder line.
func OrchestratorTitle(cat catalog.Catalog, f rules.Finding) string {
	t := cat.Text(orchestratorKey(f), sentenceParams(cat, f))
	if IsSubagentRule(f.Rule) && f.Params.ResourceType == rules.SubagentUserFolder {
		t += " " + cat.Text(subagentUserFolderKey, nil)
	}
	return t
}

// subagentUserFolderKey is the line added to a subagent finding when the file
// is in the user's folder.
const subagentUserFolderKey = "html.subagent.user_folder"

// orchestratorFixKeys are the orchestrator rules that have a step of their
// own (html.fix.<rule>), filled like their sentence. The others keep the
// generic html.fix.none line.
var orchestratorFixKeys = []string{
	"html.fix." + rules.RuleOrchestratorVulnerableVersion, "html.fix." + rules.RuleOrchestratorNetworkListen, paseoListenFixKey,
	"html.fix." + rules.RuleMCPUnpinnedLaunch, "html.fix." + rules.RuleMCPProjectAutoApprove,
	"html.fix." + rules.RuleMCPArchivedReferenceServer,
	"html.fix." + rules.RuleOpenBotUsageDataOn, "html.fix." + rules.RuleOpenBotBrowserLink, "html.fix." + rules.RuleOpenBotHostCommandsAllowed,
	"html.fix." + rules.RuleWalletReachable,
	"html.fix." + rules.RuleMCPSharedMemory,
	"html.fix." + rules.RuleOpenCodeBrowserAvailable,
	"html.fix." + rules.RuleHomeFolderTrusted,
	"html.fix." + rules.RuleTeamRepoAgentFileUncommitted,
	"html.fix." + rules.RuleMakerComponentPresent,
}

// paseoListenFixKey is Paseo's step for orchestrator_network_listen: its key
// is daemon.listen, not Paperclip's bind (BV-268).
const paseoListenFixKey = "html.fix." + rules.RuleOrchestratorNetworkListen + ".paseo"

// orchestratorFixKey is the finding's own step, "" when it has none.
func orchestratorFixKey(f rules.Finding) string {
	if f.Rule == rules.RuleOrchestratorNetworkListen && f.Params.Scope == rules.PaseoListen {
		return paseoListenFixKey
	}
	for _, k := range orchestratorFixKeys {
		if k == "html.fix."+f.Rule {
			return k
		}
	}
	return ""
}

// whenParams are the parameters of a finding's «when it does not apply» line:
// the orchestrator rules' own, nil for every other rule (unchanged).
func whenParams(f rules.Finding) map[string]string {
	if IsSentenceRule(f.Rule) {
		return orchestratorParams(f)
	}
	return nil
}
