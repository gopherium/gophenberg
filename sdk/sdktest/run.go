// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"os"
	"slices"

	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/plugintest"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// ruleRegisterOpensNothing is the rule that Register runs no statement on the share and reads no account.
	ruleRegisterOpensNothing = "register-opens-nothing"
	// fixRegisterOpensNothing is the fix of a Register that used the share or the accounts.
	fixRegisterOpensNothing = "Keep Register to building the plugin, and run statements and read accounts from Start on."
)

// pluginRun is the kit's run of one plugin: its manifest, the kit's settings, its own settings and the fakes it lent.
type pluginRun struct {
	manifest          wire.Manifest
	kitSettings       kitSettings
	envValues         map[string]string
	settingsRejection error
	shares            []*DB
	accountReaders    []*Accounts
	settingsReaders   []*Settings
}

// newPluginRun returns the run of the plugin manifest declares under kitSettings, its settings read as the site does.
func newPluginRun(manifest wire.Manifest, kitSettings kitSettings) *pluginRun {
	reader, _ := newSettings(manifest)
	envValues := make(map[string]string, len(reader.schema.Fields))
	for _, field := range reader.schema.Fields {
		envValues[field.Env] = os.Getenv(field.Env)
	}
	return &pluginRun{
		manifest: manifest, kitSettings: kitSettings, envValues: envValues, settingsRejection: reader.resolve(envValues),
	}
}

// findings runs the rules on register's plugins, the site run naming no Register or start-stop-again fault twice.
func (r *pluginRun) findings(register RegisterFunc) []Finding {
	lifecycleFindings, siteRunFindings := r.lifecycleFindings(register), r.siteRunFindings(register)
	for _, isUnderRule := range []func(Finding) bool{isUnderRegisterOrRegisterTime, isUnderStartStopAgain} {
		if slices.ContainsFunc(lifecycleFindings, isUnderRule) {
			siteRunFindings = slices.DeleteFunc(siteRunFindings, isUnderRule)
		}
	}
	return slices.Concat(lifecycleFindings, siteRunFindings,
		r.registerOpensNothingFindings(), r.settingsReadsFindings())
}

// isUnderRegisterOrRegisterTime reports whether finding falls under the rule register or register-time.
func isUnderRegisterOrRegisterTime(finding Finding) bool {
	return finding.Rule == plugintest.RuleRegister || finding.Rule == plugintest.RuleRegisterTime
}

// isUnderStartStopAgain reports whether finding falls under the rule start-stop-again.
func isUnderStartStopAgain(finding Finding) bool {
	return finding.Rule == plugintest.RuleStartStopAgain
}

// checkedRegister returns register, or one that answers why the site rejects the plugin's settings, as the site does.
func (r *pluginRun) checkedRegister(register RegisterFunc) RegisterFunc {
	if r.settingsRejection == nil {
		return register
	}
	return func(sdk.Deps) (sdk.Plugin, error) { return nil, r.settingsRejection }
}

// newDeps returns new dependencies over the kit's fakes, its share and accounts closed, and keeps the fakes.
func (r *pluginRun) newDeps() sdk.Deps {
	reader, _ := newSettings(r.manifest)
	_ = reader.resolve(r.envValues)
	share, accounts := NewDB(sdk.Postgres), NewAccounts()
	share.close()
	accounts.close()
	r.shares = append(r.shares, share)
	r.accountReaders = append(r.accountReaders, accounts)
	r.settingsReaders = append(r.settingsReaders, reader)
	return sdk.Deps{
		DatabaseURL: unreachableDatabaseURL, DB: share, Content: NewContent(), Accounts: accounts, Settings: reader,
	}
}

// registerOverClosedFakes returns register with the share and the accounts it is lent opened once it returns.
func registerOverClosedFakes(register RegisterFunc) RegisterFunc {
	return func(deps sdk.Deps) (sdk.Plugin, error) {
		defer openFakes(deps)
		return register(deps)
	}
}

// openFakes opens the kit's share and accounts that deps lends.
func openFakes(deps sdk.Deps) {
	deps.DB.(*DB).open()
	deps.Accounts.(*Accounts).open()
}

// lifecycleFindings returns the findings of the lifecycle rules pluginkit checks, each check on a new plugin.
func (r *pluginRun) lifecycleFindings(register RegisterFunc) []Finding {
	registration := pluginkit.Registration[sdk.Deps, sdk.Plugin]{
		ID: r.manifest.ID, Register: registerOverClosedFakes(r.checkedRegister(register)),
	}
	lifecycleFindings := plugintest.LifecycleFindings(registration, r.newDeps, r.kitSettings.stepBudget)
	findings := make([]Finding, len(lifecycleFindings))
	for i, finding := range lifecycleFindings {
		findings[i] = Finding(finding)
	}
	return findings
}

// registerOpensNothingFindings returns the findings of a share or accounts a Register used while they were closed.
func (r *pluginRun) registerOpensNothingFindings() []Finding {
	var findings []Finding
	if slices.ContainsFunc(r.shares, (*DB).wasUsedWhileClosed) {
		findings = append(findings, Finding{
			Rule:    ruleRegisterOpensNothing,
			Problem: "Register ran a statement on the database share before Start",
			Fix:     fixRegisterOpensNothing,
		})
	}
	if slices.ContainsFunc(r.accountReaders, (*Accounts).wasReadWhileClosed) {
		findings = append(findings, Finding{
			Rule: ruleRegisterOpensNothing, Problem: "Register read the accounts before Start", Fix: fixRegisterOpensNothing,
		})
	}
	return findings
}

// settingsReadsFindings returns each misread of the settings the run lent, once, in the order they came up.
func (r *pluginRun) settingsReadsFindings() []Finding {
	var findings []Finding
	for _, reader := range r.settingsReaders {
		for _, misread := range reader.misreads() {
			if !slices.Contains(findings, misread) {
				findings = append(findings, misread)
			}
		}
	}
	return findings
}
