package report

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// Catalog codes of the v2 Markdown. §6 lists most; the ones marked "render"
// are the headings and labels the fixed structure of §6 needs, which §6 does
// not list. CatalogKeys is the whole set: the catalog test checks it against
// messages/en.json both ways.
var staticKeys = []string{
	"report.status.green", "report.status.yellow", "report.status.red",
	"report.scope", "report.scope_sent", "report.coverage_gap",
	"section.today", "section.findings", "section.posture", "section.coverage", "section.legacy",
	"today.nothing_urgent", "today.why_this", "today.what_remains", "today.verify",
	"radius.any_project", "radius.same_project",
	"confidence.high", "confidence.medium",
	"legacy.group.one", "legacy.group.other", "legacy.also_in_v2",
	// render
	"report.title",
	"severity.red", "severity.yellow",
	"finding.part.what", "finding.part.why", "finding.part.todo", "finding.part.unknown", "finding.part.evidence",
	"evidence.edges",
	"group.family.one", "group.family.other", "group.outside_repos",
	"action.file_missing",
	"findings.none", "posture.none", "coverage.none", "coverage.binary_skipped.one", "coverage.binary_skipped.other", "coverage.claude_desktop_two_configs", "coverage.windows.wsl_containers_not_read", "legacy.none",
	"legacy.vscode.first_run", "legacy.vscode.first_run.one", "legacy.vscode.first_run.recent", "finding.cred_in_git.what.one",
	// BV-39
	"section.assumptions", "console.summary", "console.report",
	"console.title.running", "console.title.question", "console.title.done", "console.title.failed",
	// BV-43
	"section.memory", "memory.counts", "memory.not_comparable", "memory.moved", "memory.no_longer_observed.line",
	"memory.reason." + memory.ReasonRulesChanged, "memory.reason." + memory.ReasonScopeChanged, "memory.reason." + memory.ReasonSaltChanged,
	"memory.reason." + memory.ReasonMemoryLost,
	"md.silenced.config", // B9
	// BV-50
	"report.silenced.one", "report.silenced.other", "report.silenced.entry",
	"report.testdata.one", "report.testdata.other", "report.testdata.entry",
	"report.silenced.expired.one", "report.silenced.expired.other",
	"test_fixture." + rules.FixtureIgnoredScope, "test_fixture." + rules.FixtureFingerprintMatch, "memory.new_agent", "memory.new_mcp", "memory.mcp_changed",
	"console.progress.agents", "console.progress.repos", "console.progress.repos_slow", "console.progress.report",
	// CTO-38 §4.1: the project search's console lines
	"console.projects.found.one", "console.projects.found.other", "console.projects.found.other.one_folder", "console.projects.list", "console.projects.more",
	"console.projects.not_searched", "console.projects.not_searched.one", "console.projects.incomplete", "console.projects.none",
	"console.config_changed", "console.config_change.rotated", "console.config_change.fixture", "console.config_change.other",
	"console.config_confirm", "console.config_accepted", "console.config_rejected", "console.config_unconfirmed",
	// BV-68: the integrity questions and a scheduled review's notification
	"console.first_run.detecting", "console.first_run.found", "console.first_run.none", "console.first_run.picker_title",
	"console.first_run.agents_only", "console.checking.one", "console.checking.other", "console.checking.agents_only", "console.run.cancelled", "console.report_opened", "console.report_snap_hint", "console.report_not_opened", "console.press_enter",
	"html.limit.one", "html.limit.other", "html.limit.reached",
	"console.binary_changed", "console.binary_confirm", "console.state_lost", "console.state_confirm",
	// What a command says when it stops because RosmarOps or its configuration
	// changed and nobody could confirm it (each is a .why and an .action), the
	// line before starting from scratch, the hint that replaces the findings
	// question at the end of run, and the one-time move of the reports on Linux.
	"integrity.abort.binary.why", "integrity.abort.binary.action", "integrity.abort.config.why", "integrity.abort.config.action",
	"integrity.abort.state.why", "integrity.abort.state.action", "integrity.abort.unverifiable.why", "integrity.abort.unverifiable.action",
	"console.state_new_identity", "console.findings_hint", "console.reports_moved",
	// The total of findings when a project did not finish in time.
	"findings.count.at_least", "findings.count.at_least.one_project",
	// A problem summary when the unreadable configuration's agent is not known.
	"problems.summary.config_unreadable.no_agent",
	"notify.done.same", "notify.done.new.one", "notify.done.new.other", "notify.done.changed", "notify.done.not_comparable",
	"notify.aborted",
	// BV-226: what session-check says in Claude Code and the status line.
	"session.first.title", "session.changes.title", "session.item.allow_rule", "session.item.default_mode",
	"session.item.hook", "session.item.mcp", "session.item.mcp_changed", "session.item.skill", "session.item.agent",
	"session.item.more", "session.more", "session.integrity_changed",
	"statusline.line", "statusline.red.one", "statusline.red.other", "statusline.yellow.one", "statusline.yellow.other",
	"statusline.stale", "statusline.aborted", "statusline.integrity_changed",
	// BV-93, B3: a scheduled review that could not finish
	"notify.run_failed",
	// BV-137: the connect window / `rosmarops connect` console texts (4 states)
	// and the `rosmarops disconnect` confirmation.
	// BV-164: the connect offer no longer shows a number, so connect.number and
	// connect.wait are gone; connect.yes is now «Save to my space».
	"connect.q", "connect.text", "connect.yes", "connect.no",
	// BV-215: the console's yes/skip prompt (macOS and Linux) after connect.text.
	"connect.console.prompt",
	"connect.ok", "connect.done", "connect.expired", "connect.failed",
	// BV-227: what the connect window and console show while they wait.
	"connect.waiting", "connect.code", "connect.time",
	"disconnect.done",
	// BV-184: the «No me afecta» window and the console list (chrome), the
	// per-rule «when it doesn't apply» texts, and the report's dismissed
	// section and score-line note.
	"findings.q", "findings.text",
	"findings.group.new", "findings.group.rest", "findings.group.dismissed",
	// BV-236 §5: «Lo asumo» in the window and the console.
	"findings.q.accept", "findings.text.accept", "findings.accept", "findings.dismiss", "findings.group.accepted", "findings.tally", "findings.tally.accepted.one", "findings.tally.accepted.other", "findings.tally.dismissed.one", "findings.tally.dismissed.other", "findings.tally.none", "findings.console.prompt.accept", "findings.console.accepted",
	// BV-314: «Ya la he cambiado», for a key saved in git.
	"findings.rotated", "findings.when.rotated", "findings.group.rotated", "findings.tally.rotated.one", "findings.tally.rotated.other", "findings.console.rotated", "findings.console.rotated.na",
	"findings.red", "findings.yellow",
	"findings.sub.new", "findings.sub.since",
	"findings.what", "findings.when",
	"findings.count.zero", "findings.count.one", "findings.count.other",
	"findings.no", "findings.save",
	"findings.config_outside", "findings.console.dismissed", "findings.console.prompt",
	"findings.when.cred_in_git", "findings.when.cred_readable", "findings.when.cred_read_and_send",
	"findings.when.foreign_agent_config_writable", "findings.when.foreign_agent_instructions_writable",
	"findings.when.own_config_writable", "findings.when.own_instructions_writable",
	"findings.when.n8n_mcp_bridge", "findings.when.n8n_key_with_data",
	"findings.when.wallet_reachable",
	"findings.when.home_folder_trusted",
	"findings.when.team_repo_agent_file_uncommitted",
	"findings.when.project_hook_runs_repo_script", "findings.when.package_known_malicious",
	"findings.when.own_task_changed", "findings.when.config_key_case_conflict",
	"findings.when.default",
	"findings.when.orchestrator_skips_approvals", "findings.when.orchestrator_vulnerable_version",
	"findings.when.orchestrator_network_listen", "findings.when.orchestrator_open_signup",
	"findings.when.subagent_all_tools", "findings.when.subagent_permissive_mode",
	"findings.when.subagent_hook_command", "findings.when.subagent_inline_mcp",
	"report.dismissed.title", "report.dismissed.note",
	// BV-210: the problem-send window/terminal texts (§3) and the two report
	// lines (§2). The window keys are emitted by cmd/rosmarops, listed here so
	// the catalog-coverage test accounts for them, like connect.* and findings.*.
	"problems.a.title", "problems.a.text", "problems.b.title", "problems.b.text",
	"problems.send", "problems.not_now", "problems.see", "problems.comment.fold",
	"problems.comment.q", "problems.email.q", "problems.remember",
	"problems.sent", "problems.sent.email", "problems.fail",
	"problems.summary.run_unfinished", "problems.summary.step_failed", "problems.summary.time_ran_out",
	"problems.summary.output_invalid", "problems.summary.space_rejected",
	"problems.summary.config_unreadable", "problems.summary.report_not_opened", "problems.summary.several",
	"report.problems.unsent.one", "report.problems.unsent.other",
	"report.problems.sent.one", "report.problems.sent.other",
	// CTO-32 C3/C4: the terminal send prompt, the auto-send untick box and the
	// «ask again» command confirmation.
	"problems.terminal.send", "problems.autosent.body", "problems.autosent.body.one", "problems.ok", "problems.ask_again", "problems.ask.done",
	// The usage statistics question, printed by the run (cmd/rosmarops).
	"usage.ask.title", "usage.ask.why", "usage.ask.body", "usage.ask.never", "usage.ask.check", "usage.ask.off", "usage.ask.prompt",
	// BV-286: the usage statistics window on Windows (cmd/rosmarops).
	"usage.window.yes", "usage.window.no", "usage.window.thanks", "usage.window.ok",
	"usage.question.title", "usage.question.body", "usage.question.allow", "usage.question.deny",
	// The start window (cmd/rosmarops), opened with no arguments or through
	// rosmarops://run.
	"start.title", "start.title.first", "start.first.text", "start.last", "start.when.today", "start.when.yesterday",
	"start.when.days", "start.reds", "start.score", "start.check", "start.findings", "start.space.open",
	"start.space.connect", "start.checking", "start.checking.agents", "start.checking.projects.one",
	"start.checking.projects.other", "start.checking.bar", "start.cancel", "start.cancelling", "start.unavailable", "start.cancelled.first",
	"start.failed", "start.failed.text", "start.fixed.one", "start.fixed.other", "start.result.findings", "start.unreadable",
	// The start window's figures and buttons once a review is there: the
	// same problems as the Workspace and the report's header.
	"start.problems.red.one", "start.problems.red.other", "start.problems.yellow.one", "start.problems.yellow.other",
	"start.score_band", "start.report", "start.problems.open",
	// The confirmation window a Workspace link opens (cmd/rosmarops).
	"decide.reduce.title", "decide.accept.title", "decide.accept.body", "decide.dismiss.title", "decide.dismiss.body",
	"decide.file", "decide.adds", "decide.accept.done", "decide.dismiss.done", "decide.undone", "decide.many",
	// BV-271: the team mark (rosmarops usage team on|off)
	"console.usage_team_on", "console.usage_team_off",
	// The local network scan (rosmarops network scan, cmd/rosmarops).
	"network.scan.ask", "network.window.scan", "network.window.not_now",
	"network.window.yes", "network.window.no", "network.window.close", "network.window.stop", "network.window.running", "network.window.no_report",
	"network.scan.declined", "network.no_console", "network.unsupported",
	"network.no_network", "network.public", "network.confirm.own", "network.confirm.organisation",
	"network.confirm.declined", "network.maker_unknown", "network.scan.running", "network.scan.failed",
	"network.result.count", "network.result.incomplete", "network.result.stopped", "network.result.not_read", "network.result.silent", "network.result.saved",
	"network.device.new", "network.device.router", "network.device.private_address",
	"network.name.saved", "network.name.forgotten", "network.name.not_found", "network.name.invalid", "network.name.no_scan",
	// Guard: fix with one click (rosmarops fix, and the findings window).
	"guard.fix.button", "guard.fix.confirm.title", "guard.fix.confirm.body", "guard.fix.confirm.yes", "guard.fix.confirm.no",
	"guard.fix.done", "guard.fix.undo", "guard.fix.undone", "guard.fix.refused.changed", "guard.fix.refused.managed",
	"guard.fix.refused.link", "guard.fix.refused.format", "guard.undo.refused", "guard.console.prompt", "guard.html.console", "guard.html.opens", "guard.html.console.button",
	// `rosmarops repo`: what it says when the folder is not given or is not there.
	"cli.cmd.repo.no_path", "cli.cmd.repo.path_missing",
	"guard.cli.help", "guard.cli.no_recipe", "guard.link.invalid", "guard.link.not_found", "guard.undo.nothing", "guard.fix.refused.locked", "guard.fix.refused.outside_home",
	"guard.recipe.ask_edit_rule", "guard.recipe.ask_read_rule", "guard.recipe.block_reads_outside",
	"guard.recipe.manual_default_mode", "guard.recipe.sandbox_read_boundary_workspace", "guard.recipe.codex_workspace_sandbox",
	"guard.map.fixable", "guard.map.count", "guard.map.count.one", "guard.map.fixed", "guard.map.others", "guard.map.by_hand",
	"guard.map.before", "guard.map.after", "guard.fix.how_by_hand", "guard.legend.red", "guard.legend.amber", "guard.legend.blue",
	"guard.legend.green", "guard.legend.reopen", "guard.intro.title", "guard.intro.body", "guard.intro.ok", "guard.html.console.lead",
	// A change already made, one that only lowers the exposure, one change
	// for several findings, and why a finding still stands.
	"guard.applied", "guard.applied.read", "guard.reduce.button", "guard.reduce.confirm", "guard.reduce.done",
	"guard.fix.confirm.many", "guard.fix.done.many", "finding.why.shell", "finding.why.shell.more",
	"guard.reduce.done.plain", "guard.fix.check", "guard.fix.checked", "guard.fix.checked.none",
}

// mcpExternalKeys are the catalog codes of mcp_external_action (BV-117/
// BV-121): a title per category, money's asking variant, the another-model and
// vendor-note sentences, the per-provider vendor notes, and the action.
func mcpExternalKeys() []string {
	base := "finding." + rules.RuleMCPExternalAction
	keys := []string{
		base + ".title.money.asking", base + ".why.money.asking", base + ".another_model", base + ".action", base + ".vendor_note",
		base + ".why.home.assist", base + ".action.home",
	}
	for _, c := range knowledge.AllMCPCategories {
		keys = append(keys, base+".title."+c, base+".why."+c)
	}
	for _, id := range rules.MCPVendorNoteIDs() {
		keys = append(keys, base+".vendor."+id)
	}
	return keys
}

// HTMLFindingKeys are the finding.* catalog codes the HTML report renders
// directly (its bespoke heroes and titles), rather than through the html.f.*
// keys the generic rows use (TestSpanishCoverage covers those). These are the
// finding texts a reader sees in the HTML, so a Spanish report must have each
// one in es.json unless it is a sanctioned English fall-back
// (LegacyHTMLKeys). Kept in step with htmlCtx.titleText / impactText /
// renderStep2.
func HTMLFindingKeys() []string {
	pk := "finding." + rules.RulePackageKnownMalicious
	ph := "finding." + rules.RuleProjectHookRunsRepoScript
	nb := "finding." + rules.RuleN8NMCPBridge
	nk := "finding." + rules.RuleN8NKeyWithData
	keys := []string{
		pk + ".title", pk + ".why", pk + ".action",
		ph + ".title", ph + ".title.large", ph + ".what", ph + ".what.large", ph + ".impact", ph + ".fix",
		nb + ".title", nb + ".what", nb + ".step1", nb + ".step2",
		nk + ".title", nk + ".what", nk + ".step1",
	}
	keys = append(keys, computerUseKeys...)
	keys = append(keys, ActsKeys()...)
	return append(keys, mcpExternalKeys()...)
}

// CatalogKeys returns every code the v2 Markdown and the run's console
// summary can emit, sorted.
func CatalogKeys() []string {
	keys := append([]string{}, staticKeys...)
	keys = append(keys, "report.intel_stamp") // BV-100 foot stamp
	keys = append(keys, DeclaredKeys()...)    // BV-248: the console's questions and the answers line
	// The window's sentence when the review's graph cannot be used for its
	// map: English only until its Spanish is signed.
	keys = append(keys, "map.window.unavailable")
	for _, r := range rules.AllRules {
		if r == rules.RulePackageKnownMalicious {
			// BV-100: this finding has no "what"; its texts are title/why/action.
			keys = append(keys, "finding."+r+".title", "finding."+r+".why", "finding."+r+".action")
			continue
		}
		if r == rules.RuleProjectHookRunsRepoScript {
			// BV-107: title/what (+ .large), impact and fix; no generic why.
			keys = append(keys, "finding."+r+".title", "finding."+r+".title.large",
				"finding."+r+".what", "finding."+r+".what.large",
				"finding."+r+".impact", "finding."+r+".fix")
			continue
		}
		if r == rules.RuleMCPExternalAction {
			// BV-117/BV-121: a title per category (money has an asking
			// variant), the another-model and vendor sentences, and the action.
			keys = append(keys, mcpExternalKeys()...)
			continue
		}
		if r == rules.RuleN8NMCPBridge {
			// BV-175: title, what, and two steps; no generic why.
			keys = append(keys, "finding."+r+".title", "finding."+r+".what",
				"finding."+r+".step1", "finding."+r+".step2")
			continue
		}
		if r == rules.RuleN8NKeyWithData {
			// BV-175: title, what, and one step; no generic why.
			keys = append(keys, "finding."+r+".title", "finding."+r+".what", "finding."+r+".step1")
			continue
		}
		if r == rules.RuleComputerUseAppAllowed {
			// BV-193: one signed sentence per colour, no generic what/why;
			// the title's variants and the «where» line with every app.
			keys = append(keys, computerUseKeys...)
			continue
		}
		if r == rules.RuleActsWithoutYou {
			// BV-251: the title and its detail lines.
			keys = append(keys, ActsKeys()...)
			continue
		}
		if IsSentenceRule(r) {
			// BV-264: one signed sentence, its html.headline key (HTMLKeys),
			// and its «when» line (staticKeys); no finding.* texts.
			continue
		}
		keys = append(keys, "finding."+r+".title", "finding."+r+".what")
		if r == rules.RuleCredInGit {
			keys = append(keys, "finding."+r+".why.remote", "finding."+r+".why.local")
		} else {
			keys = append(keys, "finding."+r+".why")
		}
	}
	// The merged rows' texts (v3 §14.2).
	keys = append(keys, "finding.cred_read_and_send.title.multi", "finding.cred_read_and_send.what.multi",
		"finding.cred_read_and_send.why.multi", "finding.cred_readable.title.multi", "finding.cred_readable.what.multi",
		// A wallet folder several agents reach.
		"finding.wallet_reachable.title.multi", "finding.wallet_reachable.what.multi", "finding.wallet_reachable.why.multi",
		// A personal folder several agents trust.
		"finding.home_folder_trusted.title.multi", "finding.home_folder_trusted.what.multi", "finding.home_folder_trusted.why.multi")
	// BV-103: a config-writable finding whose resource is an executable paints
	// its own title (both rules) and, for the foreign rule, its own "what".
	keys = append(keys, "finding.foreign_agent_config_writable.title.executable",
		"finding.foreign_agent_config_writable.what.executable",
		"finding.own_config_writable.title.executable")
	for _, a := range rules.AllActions {
		keys = append(keys, "action."+a+".label", "action."+a+".how")
	}
	for _, c := range rules.AllCompleteness {
		keys = append(keys, "completeness."+c)
	}
	for _, a := range rules.AllAssumptions {
		keys = append(keys, "unknown."+a)
	}
	for _, p := range rules.AllPostures {
		keys = append(keys, p+".one", p+".other")
	}
	for c := range legacyTexts {
		keys = append(keys, "finding."+c+".title", "finding."+c+".why", "finding."+c+".action")
	}
	keys = append(keys, overviewKeys()...) // v3 §11.8
	sort.Strings(keys)
	return keys
}

// RenderV2Markdown renders the v2 report in the fixed order of §6 (E10):
// status and scope, today, findings, posture, memory, coverage, legacy. Every text
// comes from cat; paths, rules, fragments and ids are data.
func RenderV2Markdown(v V2, cat catalog.Catalog, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	var sb strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&sb, format, a...) }
	t := func(key string, params map[string]string) string { return cat.Text(key, params) }

	at, err := time.Parse(time.RFC3339, v.GeneratedAt)
	if err != nil {
		at = time.Now()
	}
	local := at.In(loc)
	w("# %s\n\n", t("report.title", map[string]string{"date": local.Format("2006-01-02")}))
	// BV-249 §5: the test-environment tag and the environment's sentences.
	if v.Environment.TestEnvironment() {
		w("**%s**\n\n", t("env.tag", nil))
	}
	if lines := EnvTexts(v.Environment, t); len(lines) > 0 {
		w("%s\n\n", strings.Join(lines, " "))
	}

	// 1. Status and scope. The global time limit is not a coverage code
	// (BV-155): it is left out of the gaps and the coverage list, and has its
	// own line below.
	scanErrs := make([]string, 0, len(v.Coverage.ScanErrors))
	for _, s := range v.Coverage.ScanErrors {
		if s != scan.GlobalTimeoutScope {
			scanErrs = append(scanErrs, s)
		}
	}
	gaps := len(v.Coverage.SourcesFailed) + len(v.Coverage.AgentsUnsupported) + len(scanErrs) + len(v.Coverage.Notes)
	if !v.Coverage.GraphBuilt {
		gaps++
	}
	if v.Coverage.BinarySkipped > 0 { // BV-186: binary files not opened
		gaps++
	}
	w("%s %s\n\n", statusEmoji(v.Status), t("report.status."+v.Status, nil))
	// The scope line's promise follows the real send result of this run
	// (BV-142): «sent only your encrypted results» when this review's package
	// (and any pending one) was sent; otherwise the «sent nothing» line.
	scopeKey := "report.scope"
	if v.SpaceSentDate != "" {
		scopeKey = "report.scope_sent"
	}
	scope := t(scopeKey, map[string]string{
		"time":    local.Format("2006-01-02 15:04 MST"),
		"sources": strconv.Itoa(v.Coverage.SourcesRead),
		"repos":   strconv.Itoa(v.repos),
	})
	if gaps > 0 {
		scope += " " + t("report.coverage_gap", map[string]string{"count": strconv.Itoa(gaps)})
	}
	w("%s\n\n", scope)

	// BV-210 §2: the problem-notebook lines (sent this run via the checkbox,
	// and/or still unsent).
	if v.ProblemsSentThisRun > 0 {
		w("%s\n\n", cat.Plural("report.problems.sent", v.ProblemsSentThisRun, map[string]string{"n": strconv.Itoa(v.ProblemsSentThisRun)}))
	}
	if v.ProblemsUnsent > 0 && !v.ProblemsWillAsk {
		w("%s\n\n", cat.Plural("report.problems.unsent", v.ProblemsUnsent, map[string]string{"n": strconv.Itoa(v.ProblemsUnsent)}))
	}
	// Whether usage statistics are on, with how to change it.
	if v.UsageState != "" {
		w("%s\n\n", t(v.UsageState, nil))
	}
	// BV-148: when the agent knowledge was last reviewed, and the same stale
	// warning the HTML shows when the program is more than 14 days older than it.
	w("%s\n\n", t("html.knowledge.reviewed", map[string]string{"date": knowledgeDate(cat, knowledge.ReviewedOn)}))
	if knowledgeOld(local, knowledge.ReviewedOn) {
		w("%s\n\n", t("html.knowledge.old", map[string]string{"date": knowledgeDate(cat, knowledge.ReviewedOn)}))
	}

	// The run's time limit, and whether it expired (BV-155, points 3-5).
	if v.limitMinutes > 0 {
		w("%s\n\n", cat.Plural("html.limit", v.repos, map[string]string{"projects": strconv.Itoa(v.repos), "minutes": strconv.Itoa(v.limitMinutes)}))
	}
	if v.limitReached {
		w("%s\n\n", t(limitReachedKey(v.notReviewed, v.repos), map[string]string{"left": strconv.Itoa(v.notReviewed), "projects": strconv.Itoa(v.repos)}))
	}

	byID := map[string]rules.Finding{}
	for _, f := range v.Findings {
		byID[f.ID] = f
	}

	// 2. If you do only one thing today.
	w("## %s\n\n", t("section.today", nil))
	if f, ok := byID[v.Today.FindingID]; ok && f.Rule == rules.RulePackageKnownMalicious {
		p := mdParams(cat, f)
		w("**%s**\n\n%s\n\n%s\n\n", t("finding.package_known_malicious.title", p),
			t("finding.package_known_malicious.why", p), t("finding.package_known_malicious.action", p))
	} else if f, ok := byID[v.Today.FindingID]; ok && f.Rule == rules.RuleProjectHookRunsRepoScript {
		p := mdParams(cat, f) // BV-107: title/what/impact/fix, .large when red
		w("**%s**\n\n%s\n\n%s\n\n", t(projectHookKey(f, "title"), p),
			t(projectHookKey(f, "what"), p), t(projectHookKey(f, "fix"), p))
	} else if f, ok := byID[v.Today.FindingID]; ok && f.Rule == rules.RuleMCPExternalAction {
		p := mdParams(cat, f) // BV-117/BV-121/BV-124: title, what it means, action
		w("**%s**\n\n%s\n\n%s\n\n", t(mcpTitleKey(f), p), mcpWhatItMeans(cat, f, p), mcpAction(cat, f, p))
	} else if f, ok := byID[v.Today.FindingID]; ok && (f.Rule == rules.RuleN8NMCPBridge || f.Rule == rules.RuleN8NKeyWithData) {
		p := mdParams(cat, f) // BV-175: title, what, steps
		w("**%s**\n\n%s\n\n%s", t("finding."+f.Rule+".title", p), t("finding."+f.Rule+".what", p), n8nMarkdownSteps(t, f, p))
	} else if f, ok := byID[v.Today.FindingID]; ok {
		p := mdParams(cat, f)
		w("**%s**\n\n%s\n\n", t(execVariant(f, "finding."+f.Rule+".title"), p), t(oneOf(cat, execVariant(f, "finding."+f.Rule+".what"), p), p))
		for _, a := range f.Actions {
			if a.ID != v.Today.ActionID {
				continue
			}
			writeAction(&sb, cat, f, a, false)
			w("%s\n\n", t("today.why_this", actionParams(f, a)))
			if r := v.Today.Remains; r != nil {
				rp := actionParams(f, a)
				if r.Radius != "" {
					rp["radius"] = t("radius."+r.Radius, p)
				}
				w("%s\n\n", t("today.what_remains", rp))
				if r.Radius != "" {
					w("- %s\n", t("radius."+r.Radius, p))
				}
				w("\n<details><summary>%s</summary>\n\n", t("evidence.edges", p))
				for _, id := range r.Ways {
					w("- `%s`\n", id)
				}
				w("\n</details>\n\n")
			}
			w("%s\n\n", t("today.verify", actionParams(f, a)))
		}
	} else {
		w("%s\n\n", t(rules.TodayNothingUrgent, nil))
	}

	// What every finding assumes (BV-39): the common assumptions once, per
	// agent when there are several.
	writeSharedAssumptions(&sb, cat, v.Findings)

	// 3. Findings, in the order of §2; one per credential and rule in
	// several agents (v3 §12.4), with the agents joined.
	w("## %s\n\n", t("section.findings", nil))
	if len(v.Findings) == 0 {
		w("%s\n\n", t("findings.none", nil))
	}
	rows, done := credRows(v), map[*credRow]bool{}
	for _, f := range v.Findings {
		r := rows[f.ID]
		if done[r] {
			continue
		}
		done[r], f = true, r.rep
		p := mdParams(cat, f)
		members := []rules.Finding{f}
		// A merged row (v3 §14.2): the .multi texts where they exist, and
		// each agent's actions and assumptions under its name.
		multi := func(key string) string { return key }
		if len(r.agents) > 1 {
			p["agent"] = listNames(cat, r.agents)
			members = members[:0]
			for _, id := range r.ids {
				members = append(members, byID[id])
			}
			multi = func(key string) string {
				if cat.Has(key + ".multi") {
					return key + ".multi"
				}
				return key
			}
		}
		if f.Rule == rules.RulePackageKnownMalicious { // BV-100: title/why/action
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), t("finding.package_known_malicious.title", p))
			meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
			if f.Radius != "" {
				meta = append(meta, t("radius."+f.Radius, p))
			}
			w("%s\n\n", strings.Join(meta, " · "))
			w("#### %s\n\n%s\n\n", t("finding.part.why", p), t("finding.package_known_malicious.why", p))
			w("#### %s\n\n%s\n\n", t("finding.part.todo", p), t("finding.package_known_malicious.action", p))
			continue
		}
		if f.Rule == rules.RuleProjectHookRunsRepoScript { // BV-107: what/impact/fix
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), t(projectHookKey(f, "title"), p))
			meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
			if f.Radius != "" {
				meta = append(meta, t("radius."+f.Radius, p))
			}
			w("%s\n\n", strings.Join(meta, " · "))
			w("#### %s\n\n%s\n\n", t("finding.part.what", p), t(projectHookKey(f, "what"), p))
			w("#### %s\n\n%s\n\n", t("finding.part.why", p), t("finding.project_hook_runs_repo_script.impact", p))
			w("#### %s\n\n%s\n\n", t("finding.part.todo", p), t("finding.project_hook_runs_repo_script.fix", p))
			continue
		}
		if f.Rule == rules.RuleMCPExternalAction { // BV-117/BV-121: title/why?/todo
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), t(mcpTitleKey(f), p))
			meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
			if f.Radius != "" {
				meta = append(meta, t("radius."+f.Radius, p))
			}
			w("%s\n\n", strings.Join(meta, " · "))
			w("#### %s\n\n%s\n\n", t("finding.part.why", p), mcpWhatItMeans(cat, f, p))
			w("#### %s\n\n%s\n\n", t("finding.part.todo", p), mcpAction(cat, f, p))
			continue
		}
		if f.Rule == rules.RuleN8NMCPBridge || f.Rule == rules.RuleN8NKeyWithData { // BV-175: title/why/todo(steps)
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), t("finding."+f.Rule+".title", p))
			meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
			if f.Radius != "" {
				meta = append(meta, t("radius."+f.Radius, p))
			}
			w("%s\n\n", strings.Join(meta, " · "))
			w("#### %s\n\n%s\n\n", t("finding.part.why", p), t("finding."+f.Rule+".what", p))
			w("#### %s\n\n%s", t("finding.part.todo", p), n8nMarkdownSteps(t, f, p))
			continue
		}
		if f.Rule == rules.RuleActsWithoutYou { // BV-251: the title and its detail lines
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), cat.Text("finding.acts_without_you.title", map[string]string{"agent": f.Params.Agent}))
			w("%s\n\n", strings.Join([]string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}, " · "))
			for _, l := range ActsDetail(cat, f) {
				w("%s\n\n", l)
			}
			for _, a := range f.Evidence.Assumptions {
				if !sharedAssumption[a] {
					w("- %s\n", t("unknown."+a, p))
				}
			}
			w("\n")
			continue
		}
		if IsSentenceRule(f.Rule) { // BV-264, BV-268: one signed sentence, no generic what/why
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), OrchestratorTitle(cat, f))
			w("%s\n\n", strings.Join([]string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}, " · "))
			for _, a := range f.Evidence.Assumptions {
				if !sharedAssumption[a] {
					w("- %s\n", t("unknown."+a, p))
				}
			}
			w("\n")
			continue
		}
		if f.Rule == rules.RuleComputerUseAppAllowed { // BV-193: one signed sentence (the title), no generic what/why
			w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), cat.Text(computerUseKey(f), computerUseParams(f)))
			meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
			if f.Radius != "" {
				meta = append(meta, t("radius."+f.Radius, p))
			}
			w("%s\n\n", strings.Join(meta, " · "))
			w("%s\n\n", computerUseWhereMarkdown(cat, f))
			var own []string
			for _, a := range f.Evidence.Assumptions {
				if !sharedAssumption[a] {
					own = append(own, t("unknown."+a, p))
				}
			}
			if len(own) > 0 {
				w("#### %s\n\n", t("finding.part.unknown", p))
				for _, l := range own {
					w("- %s\n", l)
				}
				w("\n")
			}
			continue
		}
		w("### %s %s\n\n", severityEmoji(finding.Severity(f.Severity)), t(multi(execVariant(f, "finding."+f.Rule+".title")), p))
		meta := []string{t("severity."+f.Severity, p), t("confidence."+f.Confidence, p)}
		if f.Radius != "" {
			meta = append(meta, t("radius."+f.Radius, p))
		}
		w("%s\n\n", strings.Join(meta, " · "))
		w("#### %s\n\n%s\n\n", t("finding.part.what", p), t(oneOf(cat, multi(execVariant(f, "finding."+f.Rule+".what")), p), p))
		w("#### %s\n\n%s\n\n", t("finding.part.why", p), t(multi(whyKey(f)), p))
		head := func(m rules.Finding) { // the agent's name, in a merged row
			if len(members) > 1 {
				w("##### %s\n\n", m.Params.Agent)
			}
		}
		acts := 0
		for _, m := range members {
			acts += len(m.Actions)
		}
		if acts > 0 { // no empty «What to do» (v3 §14.5)
			w("#### %s\n\n", t("finding.part.todo", p))
			for _, m := range members {
				if len(m.Actions) > 0 {
					head(m)
				}
				for _, a := range m.Actions {
					writeAction(&sb, cat, m, a, true)
				}
			}
		}
		w("#### %s\n\n", t("finding.part.unknown", p))
		for _, m := range members {
			mp := mdParams(cat, m)
			var own []string
			for _, a := range m.Evidence.Assumptions {
				if !sharedAssumption[a] {
					own = append(own, t("unknown."+a, mp))
				}
			}
			if len(own) > 0 {
				head(m)
				for _, l := range own {
					w("- %s\n", l)
				}
				if len(members) > 1 {
					w("\n")
				}
			}
		}
		w("\n#### %s\n\n", t("finding.part.evidence", p))
		for _, m := range f.Group.Members {
			if m.Family == "" {
				w("- %s\n", t("group.outside_repos", map[string]string{"count": strconv.Itoa(m.Count)}))
			} else {
				w("- %s\n", cat.Plural("group.family", m.Count, map[string]string{"family": untrusted.PlainText(path.Base(strings.ReplaceAll(m.Family, `\`, "/"))), "count": strconv.Itoa(m.Count)}))
			}
			for _, item := range m.Items {
				w("  - `%s`\n", untrusted.PlainText(item))
			}
		}
		w("\n<details><summary>%s</summary>\n\n", t("evidence.edges", p))
		var edges []string
		for _, m := range members {
			edges = append(edges, m.Evidence.Edges...)
		}
		for _, e := range uniqueSorted(edges) {
			w("- `%s`\n", e)
		}
		w("\n</details>\n\n")
	}

	// 4. Posture.
	w("## %s\n\n", t("section.posture", nil))
	shown := false
	for _, p := range v.Posture {
		if p.Count == 0 || p.Code == rules.PostureInTemplatesOnly && listedAsTestData(p, v.TestData) {
			continue
		}
		shown = true
		params := map[string]string{"count": strconv.Itoa(p.Count)}
		for c, n := range p.ByClass {
			params[c] = strconv.Itoa(n)
		}
		w("- %s\n", cat.Plural(p.Code, p.Count, params))
	}
	switch {
	case shown:
		w("\n")
	case v.TestData.Count == 0: // A7: the test-data block below says it
		w("%s\n\n", t("posture.none", nil))
	}

	// Keys treated as test data by default (v3 §12.4): always shown, with
	// their files.
	if td := v.TestData; td.Count > 0 {
		w("%s\n\n", cat.Plural("report.testdata", td.Count, map[string]string{"count": strconv.Itoa(td.Count)}))
		for _, f := range td.Files {
			w("- %s\n", t("report.testdata.entry", map[string]string{"repo": untrusted.PlainText(f.Repo), "path": untrusted.PlainText(f.Path)}))
		}
		w("\n")
	}

	// Test data silenced by the user (M10–M11): always shown.
	if sl := v.Silenced; len(sl.Entries) > 0 {
		w("%s\n\n", cat.Plural("report.silenced", sl.Count, map[string]string{"count": strconv.Itoa(sl.Count)}))
		for _, e := range sl.Entries {
			w("- %s\n", t("report.silenced.entry", map[string]string{"repo": untrusted.PlainText(e.Repo), "path": untrusted.PlainText(e.Path), "note": untrusted.PlainText(e.Note), "expires_on": e.ExpiresOn}))
		}
		w("\n")
		if sl.Expired > 0 {
			w("%s\n\n", cat.Plural("report.silenced.expired", sl.Expired, map[string]string{"count": strconv.Itoa(sl.Expired)}))
		}
		for _, g := range sl.Guards {
			w("- %s\n", t("test_fixture."+g.Guard, map[string]string{"repo": untrusted.PlainText(g.Repo), "path": untrusted.PlainText(g.Path)}))
		}
		if len(sl.Guards) > 0 {
			w("\n")
		}
	}

	// Hidden by the configuration (B9): each allow_list entry that hid a
	// warning, with its list, identifier and note; never a secret's value.
	if len(v.hidden) > 0 {
		w("## %s\n\n", t("md.silenced.config", nil))
		for _, e := range v.hidden {
			w("- `allow_list.%s` · `%s` · %s\n", e.List, untrusted.PlainText(e.ID), untrusted.PlainText(e.Note))
		}
		w("\n")
	}

	// How your agents work (v3 §11.8): after the posture, before the memory.
	renderOverviewMarkdown(v, cat, w)

	// Memory (BV-43): only when there is an earlier memory to compare with,
	// or a new agent (M5).
	if !v.memoryPrev && !v.memoryLost && len(v.NewAgents)+len(v.NewMCP) > 0 {
		w("## %s\n\n", t("section.memory", nil))
		for _, a := range v.NewAgents {
			w("%s\n\n", t("memory.new_agent", map[string]string{"agent": a}))
		}
		for _, s := range v.NewMCP { // v3 §13.3
			w("%s\n\n", t("memory.new_mcp", mcpParams(cat, s)))
		}
	}
	if v.memoryPrev || v.memoryLost { // B8: a lost memory says why nothing compares
		m := v.Memory
		w("## %s\n\n", t("section.memory", nil))
		for _, s := range v.MCPChanged { // BV-91 (D4): changed destination first
			w("%s\n\n", t("memory.mcp_changed", mcpParams(cat, s)))
		}
		for _, a := range v.NewAgents {
			w("%s\n\n", t("memory.new_agent", map[string]string{"agent": a}))
		}
		for _, s := range v.NewMCP { // v3 §13.3
			w("%s\n\n", t("memory.new_mcp", mcpParams(cat, s)))
		}
		w("%s\n", t("memory.counts", map[string]string{
			"new": strconv.Itoa(m.Counts[memory.VerdictNew]), "still": strconv.Itoa(m.Counts[memory.VerdictStillObserved]),
			"gone": strconv.Itoa(m.Counts[memory.VerdictNoLongerObserved]), "again": strconv.Itoa(m.Counts[memory.VerdictObservedAgain]),
		}))
		if m.Reason != "" {
			w("\n%s\n", t("memory.not_comparable", map[string]string{"reason": t("memory.reason."+m.Reason, nil)}))
		}
		for _, mv := range m.Moved {
			w("\n%s\n", t("memory.moved", map[string]string{"rule": mv.Rule}))
		}
		for _, g := range m.NoLongerObserved {
			w("\n%s\n", t("memory.no_longer_observed.line", map[string]string{
				"severity": t("severity."+g.Severity, nil), "rule": g.Rule, "open_since": g.OpenSince, "last_report": g.LastReport + ".md",
			}))
		}
		w("\n")
	}

	// 5. Coverage.
	w("## %s\n\n", t("section.coverage", nil))
	if gaps == 0 {
		w("%s\n", t("coverage.none", nil))
	}
	for _, f := range v.Coverage.SourcesFailed {
		w("- `%s` — `%s`\n", untrusted.PlainText(f.Path), untrusted.PlainText(f.Reason))
	}
	for _, a := range v.Coverage.AgentsUnsupported {
		w("- `%s` — `%s`\n", untrusted.PlainText(a.Platform), untrusted.PlainText(a.ConfigPath))
	}
	for _, s := range scanErrs {
		w("- `%s`\n", untrusted.PlainText(s))
	}
	if !v.Coverage.GraphBuilt {
		w("- `graph.v2.json`\n")
	}
	if v.Coverage.BinarySkipped > 0 { // BV-186
		w("- %s\n", cat.Plural("coverage.binary_skipped", v.Coverage.BinarySkipped, map[string]string{"n": strconv.Itoa(v.Coverage.BinarySkipped)}))
	}
	for _, n := range v.Coverage.Notes { // BV-193 D3: informational notes, full signed sentence
		w("- %s\n", t(n, nil))
	}
	w("\n")
	// What this system does not check yet: shown here, not a gap (decision
	// 2026-10-29, point 3).
	if len(v.NotChecked) > 0 {
		w("**%s** %s\n\n", t(v.naKey("title"), nil), t(v.naKey("intro"), nil))
		for _, code := range v.NotChecked {
			w("- %s\n", t(v.naKey(code), nil))
		}
		w("\n")
	}

	// 6. Other checks (legacy).
	w("## %s\n\n", t("section.legacy", nil))
	// A first run of the extensions collector says so (A5).
	if fr := v.vscodeFirstRun; fr != nil {
		key := cat.One("legacy.vscode.first_run", fr.Recorded) // BV-232 §6
		if fr.Recent > 0 {
			key = "legacy.vscode.first_run.recent"
		}
		w("%s\n\n", t(key, map[string]string{"count": strconv.Itoa(fr.Recorded)}))
	}
	if len(v.Legacy.Groups) == 0 {
		w("%s\n\n", t("legacy.none", nil))
	}
	for _, g := range v.Legacy.Groups {
		params := map[string]string{
			"category": g.Category, "detail": untrusted.PlainText(g.Detail), "count": strconv.Itoa(g.Count),
			"family": untrusted.PlainText(path.Base(strings.ReplaceAll(g.Family, `\`, "/"))), "repos": strconv.Itoa(len(g.Repos)),
		}
		w("<details><summary>%s %s · <code>%s</code> · <code>%s</code></summary>\n\n",
			severityEmoji(finding.Severity(g.Severity)), cat.Plural("legacy.group", g.Count, params), g.Category, params["detail"])
		if legacyTexts[g.Category] { // its own texts, in this language (BV-94)
			w("**%s**\n\n%s\n\n%s\n\n", t("finding."+g.Category+".title", nil), t("finding."+g.Category+".why", nil), t("finding."+g.Category+".action", nil))
		}
		if g.AlsoInV2 {
			w("%s\n\n", t("legacy.also_in_v2", params))
		}
		for _, m := range g.members {
			w("- `%s`\n", untrusted.PlainText(m))
		}
		w("\n</details>\n\n")
	}
	// BV-100: the threat-data stamp at the foot. No match is not clean.
	if v.Provenance.IntelVersion != "" {
		w("%s\n", t("report.intel_stamp", map[string]string{
			"version": v.Provenance.IntelVersion, "date": v.Provenance.IntelPublishedAt,
		}))
	}
	return sb.String()
}

// legacyTexts are the technical-report categories with their own catalog
// texts (finding.<category>.title, .why and .action), shown in their group:
// own_task_changed (BV-93, B2) and config_key_case_conflict (BV-94, B5).
var legacyTexts = map[string]bool{"own_task_changed": true, "config_key_case_conflict": true, "project_search_incomplete": true}

// sharedAssumptions are in nearly every edge and change nothing (§1, base
// group): shown once, before the findings, not in each one (BV-39).
var sharedAssumptions = []string{
	graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented,
	graph.AssumeNoPreToolUseHookBlocks, graph.AssumeBashToolAvailable,
}

var sharedAssumption = func() map[string]bool {
	m := map[string]bool{}
	for _, a := range sharedAssumptions {
		m[a] = true
	}
	return m
}()

// writeSharedAssumptions renders section.assumptions: for each agent with
// findings, the shared assumptions its findings carry, one line each, with
// {agent} that agent; an agent subtitle when there are several agents.
func writeSharedAssumptions(sb *strings.Builder, cat catalog.Catalog, fs []rules.Finding) {
	var agents []string
	carried := map[string]map[string]bool{}
	for _, f := range fs {
		if rules.IsMachineFinding(f) {
			continue // no agent
		}
		a := f.Params.Agent
		if carried[a] == nil {
			carried[a] = map[string]bool{}
			agents = append(agents, a)
		}
		for _, x := range f.Evidence.Assumptions {
			carried[a][x] = true
		}
	}
	if len(agents) == 0 {
		return
	}
	fmt.Fprintf(sb, "## %s\n\n", cat.Text("section.assumptions", nil))
	for _, a := range agents {
		if len(agents) > 1 {
			fmt.Fprintf(sb, "### %s\n\n", a)
		}
		for _, x := range sharedAssumptions {
			if carried[a][x] {
				fmt.Fprintf(sb, "- %s\n", cat.Text("unknown."+x, map[string]string{"agent": a}))
			}
		}
		sb.WriteString("\n")
	}
}

// writeAction renders one action: label and completeness (in a finding's
// list), how, the file and the literal fragment, or the locations.
func writeAction(sb *strings.Builder, cat catalog.Catalog, f rules.Finding, a rules.Action, listed bool) {
	p := actionParams(f, a)
	if listed {
		fmt.Fprintf(sb, "**%s** · %s\n\n", cat.Text("action."+a.Code+".label", p), cat.Text("completeness."+a.Completeness, p))
	}
	fmt.Fprintf(sb, "%s\n\n", cat.Text("action."+a.Code+".how", p))
	if a.File != "" {
		fmt.Fprintf(sb, "`%s`\n\n", untrusted.PlainText(a.File))
		if !a.FileExists {
			fmt.Fprintf(sb, "%s\n\n", cat.Text("action.file_missing", p))
		}
	}
	if a.Value != "" {
		fmt.Fprintf(sb, "```json\n%s\n```\n\n", untrusted.VisiblePaste(a.Value))
	}
	for _, l := range a.Locations {
		fmt.Fprintf(sb, "- `%s`\n", untrusted.PlainText(l))
	}
	if len(a.Locations) > 0 {
		sb.WriteString("\n")
	}
}

// findingParams are the catalog params of a finding.
// cut shortens s to at most n runes (BV-111: the backend value is bounded
// before it reaches any output).
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// mdParams are findingParams with what needs the page's language:
// home_folder_trusted's {folder} label.
func mdParams(cat catalog.Catalog, f rules.Finding) map[string]string {
	p := findingParams(f)
	if IsHomeFolderRule(f.Rule) {
		p["folder"] = folderLabel(cat, f.Params.Scope)
	}
	if IsTeamRepoRule(f.Rule) {
		for k, v := range teamRepoParams(f) {
			p[k] = v
		}
	}
	return p
}

func findingParams(f rules.Finding) map[string]string {
	p := map[string]string{
		"agent": f.Params.Agent, "service": f.Params.Service, "scope": f.Params.Scope,
		"class": f.Params.Class, "target_agent": f.Params.TargetAgent,
		"resource_type": f.Params.ResourceType, "count": strconv.Itoa(f.Params.Count),
	}
	p["service_name"], p["cred_label"] = serviceName(f.Params.Service), credLabel(f)
	p["cred_id"] = f.Params.CredID
	if f.Rule == rules.RuleWalletReachable {
		p["wallet"] = walletName(f.Params.Service)
	}
	p["date"] = declaredDay(nil, f.Params.DeclaredOn) // BV-248
	// BV-111: {backend} is Hermes Agent's unrecognized terminal.backend value,
	// read from disk, sanitized and cut to 40 characters.
	if f.Params.Backend != "" {
		p["backend"] = cut(untrusted.PlainText(f.Params.Backend), 40)
	}
	// BV-100: package_known_malicious params.
	p["package"], p["version"], p["intel_id"] = f.Params.Package, f.Params.Version, f.Params.IntelID
	if len(f.Group.Members) > 0 && f.Group.Members[0].Family != "" {
		p["family"] = untrusted.PlainText(path.Base(strings.ReplaceAll(f.Group.Members[0].Family, `\`, "/")))
	}
	// BV-107: {file} is the project configuration file and {script} the
	// project-relative script it runs; both are data read from disk, sanitized.
	if f.Rule == rules.RuleProjectHookRunsRepoScript {
		if len(f.Evidence.Locations) > 0 {
			p["file"] = untrusted.PlainText(f.Evidence.Locations[0])
		}
		if len(f.Evidence.Locations) > 1 {
			p["script"] = untrusted.PlainText(f.Evidence.Locations[1])
		}
	}
	// BV-175: {server} is the n8n MCP server entry's name, {path} the n8n user
	// folder; both are data read from disk, sanitized. The key value is never
	// read, so it never reaches a param.
	if f.Rule == rules.RuleN8NMCPBridge {
		p["server"] = untrusted.PlainText(f.Params.Server)
	}
	if f.Rule == rules.RuleN8NKeyWithData && len(f.Evidence.Locations) > 0 {
		p["path"] = untrusted.PlainText(f.Evidence.Locations[0])
	}
	return p
}

// n8nMarkdownSteps is the «What to do» of an n8n finding (BV-175) as a Markdown
// list: two steps for n8n_mcp_bridge, one for n8n_key_with_data.
func n8nMarkdownSteps(t func(string, map[string]string) string, f rules.Finding, p map[string]string) string {
	out := "- " + t("finding."+f.Rule+".step1", p) + "\n"
	if f.Rule == rules.RuleN8NMCPBridge {
		out += "- " + t("finding."+f.Rule+".step2", p) + "\n"
	}
	return out + "\n"
}

// projectHookKey is the catalog code for part ("title", "what", "impact" or
// "fix") of a project_hook_runs_repo_script finding (BV-107): the ".large"
// variant of title and what when the script is large (red).
func projectHookKey(f rules.Finding, part string) string {
	k := "finding.project_hook_runs_repo_script." + part
	if f.Severity == rules.SeverityRed && (part == "title" || part == "what") {
		return k + ".large"
	}
	return k
}

// execVariantKeys are the catalog codes with an ".executable" variant for a
// config-writable finding whose resource is an executable (BV-103): the title
// of both rules (in the Markdown/AI "finding.*" copy and the HTML "html.f.*"
// copy), plus the "what" (Markdown) and "impact" (HTML) of
// foreign_agent_config_writable. Only the painted text changes; the finding
// id, rule, severity and schema do not.
var execVariantKeys = map[string]bool{
	"finding.foreign_agent_config_writable.title": true,
	"finding.foreign_agent_config_writable.what":  true,
	"html.f.foreign_agent_config_writable.title":  true,
	"html.f.foreign_agent_config_writable.impact": true,
	"finding.own_config_writable.title":           true,
	"html.f.own_config_writable.title":            true,
}

// execVariant returns key with an ".executable" suffix when f is a
// config-writable finding (foreign_agent_config_writable or own_config_writable)
// about an executable resource and key has such a variant; otherwise key
// unchanged (BV-103). It picks only the text; it reads no schema field beyond
// the resource type the engine already records.
func execVariant(f rules.Finding, key string) string {
	if f.Params.ResourceType != graph.ResourceAgentExecutable {
		return key
	}
	switch f.Rule {
	case rules.RuleForeignAgentConfigWritable, rules.RuleOwnConfigWritable:
		if execVariantKeys[key] {
			return key + ".executable"
		}
	}
	return key
}

// serviceNames are the display names of services (BV-38, literal table).
var serviceNames = map[string]string{
	"supabase": "Supabase", "openai": "OpenAI", "openrouter": "OpenRouter", "anthropic": "Anthropic",
	"github": "GitHub", "npm": "npm", "railway": "Railway", "stripe": "Stripe", "aws": "AWS", "slack": "Slack",
	"google": "Google (Gemini)",
}

// serviceName is the display name of a service; any other, unknown
// included, is "the service it belongs to".
func serviceName(service string) string {
	if n, ok := serviceNames[service]; ok {
		return n
	}
	return "the service it belongs to"
}

// credLabel is the label of a finding's credential (BV-38): "database
// credential" for a db_credential, "secret" for an unknown service, else
// the service name, the scope when there is one, and "key".
func credLabel(f rules.Finding) string {
	switch {
	case f.CredType() == graph.CredentialDBCredential:
		return "database credential"
	// The labels of a Stripe webhook secret and of wallet keys.
	case f.CredType() == graph.CredentialWebhookSecret && f.Params.Service == "stripe":
		return "Stripe webhook secret"
	case f.Params.Service == graph.ServiceWallet:
		return "wallet private key"
	case f.Params.Service == graph.ServiceWalletRecoveryPhrase:
		return "wallet recovery phrase"
	case f.Params.Service == graph.ServiceUnknown:
		return "secret"
	case f.Params.Scope != "":
		return serviceName(f.Params.Service) + " " + f.Params.Scope + " key"
	}
	return serviceName(f.Params.Service) + " key"
}

// actionParams are the finding's params and the action's file and key.
func actionParams(f rules.Finding, a rules.Action) map[string]string {
	p := findingParams(f)
	p["file"], p["key"], p["magnitude"] = untrusted.PlainText(a.File), a.Key, strconv.Itoa(a.Magnitude)
	return p
}

// whyKey is a finding's why text: cred_in_git's says whether a repository
// declares a remote (§9.2).
// listedAsTestData reports a posture line every credential of which is in
// the report.testdata list (v3 §14.5, as amended in BV-58): the list then
// says it all. One credential missing, and the line stays as it was.
func listedAsTestData(p rules.Posture, td rules.TestData) bool {
	if td.Count == 0 || len(p.Creds()) == 0 {
		return false
	}
	listed := map[string]bool{}
	for _, c := range td.Creds {
		listed[c] = true
	}
	for _, c := range p.Creds() {
		if !listed[c] {
			return false
		}
	}
	return true
}

func whyKey(f rules.Finding) string {
	if f.Rule == rules.RuleCredInGit {
		if f.Params.HasRemote != nil && *f.Params.HasRemote {
			return "finding.cred_in_git.why.remote"
		}
		return "finding.cred_in_git.why.local"
	}
	return "finding." + f.Rule + ".why"
}

// computerUseWhereMarkdown is a desktop finding's «where» line in the
// Markdown: every app, by name, and "*" said as all apps.
func computerUseWhereMarkdown(cat catalog.Catalog, f rules.Finding) string {
	var parts []string
	for _, a := range f.Evidence.Locations {
		if a == computerUseAllApps {
			parts = append(parts, cat.Text("html.where.all_apps", nil))
			continue
		}
		parts = append(parts, "`"+untrusted.PlainText(a)+"`")
	}
	return cat.Text("html.where", nil) + " " + strings.Join(parts, ", ")
}
