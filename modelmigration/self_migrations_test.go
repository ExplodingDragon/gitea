// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package modelmigration

import (
	"testing"

	"gitea.dev/modelmigration/base"
	"gitea.dev/modelmigration/migrationtest"
	"gitea.dev/modelmigration/v1_14"
	"gitea.dev/modelmigration/v29"
	codespace_model "gitea.dev/models/codespace"
	pages_model "gitea.dev/models/pages"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

type teamBeforeSelfMigration372 struct {
	ID              int64 `xorm:"pk autoincr"`
	OrgID           int64 `xorm:"INDEX"`
	LowerName, Name string
}

func (*teamBeforeSelfMigration372) TableName() string {
	return "team"
}

type actionTaskBeforeSelfMigration373 struct {
	ID       int64 `xorm:"pk"`
	RunnerID int64 `xorm:"index"`
}

func (*actionTaskBeforeSelfMigration373) TableName() string {
	return "action_task"
}

type actionRunnerBeforeSelfMigration373 struct {
	ID   int64  `xorm:"pk"`
	Name string `xorm:"VARCHAR(255)"`
}

func (*actionRunnerBeforeSelfMigration373) TableName() string {
	return "action_runner"
}

func TestMain(m *testing.M) {
	migrationtest.MainTest(m)
}

func prepareSelfMigrationTables(t *testing.T, x base.EngineMigration) {
	t.Helper()
	require.NoError(t, v29.AddCodespaceTables(t.Context(), x))
	require.NoError(t, v29.AddPagesTables(t.Context(), x))
	// Patch 1 skips constraints; the old server added the unique indexes on startup.
	type PagesDomain struct {
		Host string `xorm:"VARCHAR(253) NOT NULL UNIQUE"`
	}
	type PagesInstance struct {
		TokenHash string `xorm:"VARCHAR(64) NOT NULL UNIQUE"`
	}
	type PagesVersion struct {
		RepoID      int64  `xorm:"NOT NULL UNIQUE(repo_digest)"`
		TarGzSHA256 string `xorm:"'tar_gz_sha256' CHAR(64) NOT NULL UNIQUE(repo_digest)"`
	}
	_, err := x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true}, new(PagesDomain), new(PagesInstance), new(PagesVersion))
	require.NoError(t, err)
	require.NoError(t, v29.AddCodespaceManagerRegistrationTokenTable(t.Context(), x))
	require.NoError(t, v29.DropCodespaceQueuedTimeoutIndex(t.Context(), x))
	type PublicKey struct {
		ID   int64 `xorm:"pk autoincr"`
		Type int
	}
	type DbfsMeta struct {
		ID       int64 `xorm:"pk autoincr"`
		FullPath string
	}
	type DbfsData struct {
		ID     int64 `xorm:"pk autoincr"`
		MetaID int64
	}
	require.NoError(t, x.Sync(new(PublicKey), new(DbfsMeta), new(DbfsData)))

	// Freeze the columns used by the official migrations following self 375.
	type ActionRun struct {
		ID             int64  `xorm:"pk autoincr"`
		RawConcurrency string `xorm:"VARCHAR(255)"`
	}
	type ActionRunJob ActionRun
	type Attachment struct {
		ID   int64 `xorm:"pk autoincr"`
		UUID string
	}
	type UserSetting struct {
		ID           int64 `xorm:"pk autoincr"`
		UserID       int64
		SettingKey   string
		SettingValue string `xorm:"TEXT"`
	}
	type ActionRunnerToken struct {
		ID       int64 `xorm:"pk autoincr"`
		OwnerID  int64
		RepoID   int64
		IsActive bool
	}
	type RepoArchiver struct {
		ID int64 `xorm:"pk autoincr"`
	}
	require.NoError(t, x.Sync(new(ActionRun), new(ActionRunJob), new(Attachment), new(UserSetting), new(ActionRunnerToken), new(RepoArchiver)))

	type PackageProperty struct {
		ID   int64 `xorm:"pk autoincr"`
		Name string
	}
	type Repository struct {
		ID              int64 `xorm:"pk"`
		LatestReleaseID int64 `xorm:"NOT NULL DEFAULT 0"`
	}
	type RepoUnit struct {
		ID     int64 `xorm:"pk autoincr"`
		RepoID int64
		Type   int
		Config string `xorm:"TEXT"`
	}
	type ProtectedTag struct {
		ID                                 int64 `xorm:"pk autoincr"`
		RepoID                             int64
		NamePattern                        string
		AllowlistUserIDs, AllowlistTeamIDs string `xorm:"TEXT"`
	}
	type Mirror struct {
		ID int64 `xorm:"pk autoincr"`
	}
	type PushMirror Mirror
	type oauth2Application Mirror
	require.NoError(t, x.Sync(new(PackageProperty), new(Repository), new(RepoUnit), new(ProtectedTag),
		new(Mirror), new(PushMirror), new(oauth2Application), new(v1_14.OAuth2Grant), new(actionRunnerBeforeSelfMigration373)))
}

func TestUpgradeSelfDatabaseFrom375(t *testing.T) {
	testUpgradeSelfWithExistingInstances(t, 375)
}

func TestUpgradeSelfDatabaseFrom382(t *testing.T) {
	testUpgradeSelfWithExistingInstances(t, 382)
}

func testUpgradeSelfWithExistingInstances(t *testing.T, from int64) {
	t.Helper()
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Version))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	prepareSelfMigrationTables(t, x)
	require.NoError(t, v29.ResetLegacyCodespaceInstancesAndUpdateSchema(t.Context(), x))
	_, err := x.Insert(&Version{Version: from})
	require.NoError(t, err)

	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	preserved := map[string][]map[string][]byte{}
	for table, row := range map[string]map[string]any{
		"codespace":                            {"user_id": 1, "repo_id": 1, "ref_name": "main", "environment_tag": "standard", "dev_container_content": "{}", "status": "running", "secrets_encrypted": "instance-ciphertext"},
		"codespace_gitea_token":                {"codespace_id": 1, "token_hash": "hash", "token_salt": "salt", "token_last_eight": "12345678", "token_encrypted": "token-ciphertext"},
		"codespace_ssh_key":                    {"codespace_id": 1, "key_id": 1},
		"codespace_open_token":                 {"code_hash": "open-code", "codespace_id": 1, "user_id": 1, "manager_id": 1, "endpoint_id": "workspace", "expires_unix": 100},
		"codespace_user_secret":                {"user_id": 1, "name": "TOKEN", "data_encrypted": "personal-ciphertext"},
		"codespace_manager":                    {"name": "manager", "secret_hash": "manager-hash", "secret_salt": "salt", "tags_json": "[]"},
		"codespace_manager_registration_token": {"token": "registration-token", "user_id": 1, "is_active": true},
		"codespace_permission_authorization":   {"user_id": 1, "source_repo_id": 1, "request_hash": "request-hash"},
		"codespace_permission_repository":      {"authorization_id": 1, "target_repo_id": 2, "unit_type": 1, "requested_mode": 2, "granted_mode": 2},
		"public_key":                           {"type": 4},
		"dbfs_meta":                            {"full_path": "1:codespace_log/1.log"},
		"dbfs_data":                            {"meta_id": 1},
		"pages_site":                           {"repo_id": 1, "enabled": true, "current_version_id": 1, "pages_updated_unix_nano": 123},
		"pages_version":                        {"repo_id": 1, "tar_gz_sha256": digest, "origin_type": "upload", "created_unix": 123},
		"pages_instance":                       {"root_url": "https://pages.example.test", "token_hash": "pages-token"},
		"pages_domain":                         {"repo_id": 1, "host": "site.example.test", "txt_token": "txt-token", "state": "active", "txt_result": "valid", "created_unix_nano": 123},
		"pages_instance_site":                  {"instance_id": 1, "repo_id": 1, "actual_tar_gz_sh_a256": digest, "config_applied": true, "default_published": true},
		"user_setting":                         {"user_id": 1, "setting_key": "unrelated-setting", "setting_value": "preserved"},
	} {
		_, err := x.Table(table).Insert(row)
		require.NoError(t, err, table)
		preserved[table], err = x.Query("SELECT * FROM " + table)
		require.NoError(t, err, table)
	}
	result := preserved["pages_instance_site"][0]
	result["actual_tar_gz_sha256"] = result["actual_tar_gz_sh_a256"]
	delete(result, "actual_tar_gz_sh_a256")
	preserved["codespace_dev_container_template"], err = x.Query("SELECT * FROM codespace_dev_container_template")
	require.NoError(t, err)
	for table, row := range map[string]map[string]any{
		"package_property":    {"name": "cran.rvserion"},
		"repository":          {"id": 1, "latest_release_id": 42},
		"repo_unit":           {"repo_id": 1, "type": 4, "config": "{}"},
		"protected_tag":       {"repo_id": 1, "name_pattern": "v*", "allowlist_user_i_ds": "[2]", "allowlist_team_i_ds": "[3]"},
		"action_run":          {"raw_concurrency": "run-group"},
		"action_run_job":      {"raw_concurrency": "job-group"},
		"attachment":          {"uuid": "existing-attachment"},
		"action_runner_token": {"owner_id": 7, "repo_id": 1, "is_active": true},
	} {
		_, err := x.Table(table).Insert(row)
		require.NoError(t, err, table)
	}
	_, err = x.Table("user_setting").Insert(map[string]any{"user_id": 1, "setting_key": "activitypub.priv_pem", "setting_value": "obsolete"})
	require.NoError(t, err)
	// Reproduce the released schema before letting Migrate read the starting version.
	for _, m := range getPendingMigrations(375, prepareMigrationTasks()) {
		if m.idNumber >= from {
			break
		}
		require.NoError(t, m.Migrate(t.Context(), x))
	}
	before := migrationtest.LoadTableSchemasMap(t, x)
	if from == 375 {
		assert.Nil(t, before["attachment"].GetColumn("hash_sha256"))
		assert.Nil(t, before["action_run"].GetColumn("workflow_ref"))
		assert.Contains(t, before, "repo_archiver")
		assert.NotContains(t, before, "pull_merge_queue_entry")
	} else {
		assert.NotContains(t, before, "repo_archiver")
		assert.Contains(t, before, "pull_merge_queue_entry")
	}
	assert.NotNil(t, before["pages_instance_site"].GetColumn("actual_tar_gz_sh_a256"))
	assert.Nil(t, before["oauth2_grant"].GetColumn("device_code_hash"))

	for _, phase := range []string{"upgrade", "restart"} {
		require.NoError(t, Migrate(t.Context(), x), phase)
		version, err := GetCurrentDBVersion(x)
		require.NoError(t, err)
		assert.EqualValues(t, 391, version, phase)
		for table, expected := range preserved {
			actual, err := x.Query("SELECT * FROM " + table)
			require.NoError(t, err, table)
			assert.Equal(t, expected, actual, "%s: %s", phase, table)
		}
	}
	var hash, workflowRef, runGroup, jobGroup []string
	require.NoError(t, x.Table("attachment").Cols("hash_sha256").Find(&hash))
	require.NoError(t, x.Table("action_run").Cols("workflow_ref").Find(&workflowRef))
	require.NoError(t, x.Table("action_run").Cols("raw_concurrency").Find(&runGroup))
	require.NoError(t, x.Table("action_run_job").Cols("raw_concurrency").Find(&jobGroup))
	assert.Equal(t, []string{""}, hash)
	assert.Equal(t, []string{""}, workflowRef)
	assert.Equal(t, []string{"run-group"}, runGroup)
	assert.Equal(t, []string{"job-group"}, jobGroup)
	var ownerIDs []int64
	require.NoError(t, x.Table("action_runner_token").Cols("owner_id").Find(&ownerIDs))
	assert.Equal(t, []int64{0}, ownerIDs)
	after := migrationtest.LoadTableSchemasMap(t, x)
	assert.Contains(t, after, "pull_merge_queue_entry")
	assert.NotContains(t, after, "repo_archiver")
	assert.Contains(t, after, "oauth2_device_authorization")
	assert.Contains(t, after, "action_runner_group")
	assert.Contains(t, after, "action_runner_access")
	for table, column := range map[string]string{
		"oauth2_grant": "device_code_hash", "oauth2_application": "enable_device_flow",
		"action_runner": "group_id", "action_runner_token": "group_id", "action_run_job": "runs_on_group",
		"mirror": "use_owner_ssh_key", "push_mirror": "use_owner_ssh_key",
	} {
		assert.NotNil(t, after[table].GetColumn(column), table)
	}
	assert.Nil(t, after["repository"].GetColumn("latest_release_id"))
	var names, releases, tags []string
	require.NoError(t, x.Table("package_property").Cols("name").Find(&names))
	require.NoError(t, x.Table("repo_unit").Cols("config").Find(&releases))
	require.NoError(t, x.Table("protected_tag").Cols("config").Find(&tags))
	assert.Equal(t, []string{"cran.rversion"}, names)
	assert.Equal(t, []string{`{"LatestReleaseID":42}`}, releases)
	require.Len(t, tags, 1)
	assert.JSONEq(t, `{"allowlist_user_ids":[2],"allowlist_team_ids":[3]}`, tags[0])
	for _, bean := range []any{new(pages_model.Domain), new(pages_model.InstanceResult)} {
		model, err := x.TableInfo(bean)
		require.NoError(t, err)
		actual := after[model.Name]
		assert.ElementsMatch(t, model.ColumnsSeq(), actual.ColumnsSeq(), model.Name)
		assert.Equal(t, model.Indexes, actual.Indexes, model.Name)
		assert.Equal(t, model.PrimaryKeys, actual.PrimaryKeys, model.Name)
	}
	for table := range preserved {
		if table == "pages_instance_site" || table == "pages_domain" {
			continue // compared against the new model above
		}
		assert.Equal(t, before[table].ColumnsSeq(), after[table].ColumnsSeq(), table)
		assert.Equal(t, before[table].Indexes, after[table].Indexes, table)
	}
}

func TestUpgradeSelfDatabaseFrom372(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0,
		new(Version),
		new(teamBeforeSelfMigration372),
		new(actionTaskBeforeSelfMigration373),
	)
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	prepareSelfMigrationTables(t, x)

	_, err := x.Insert(&Version{Version: 372})
	require.NoError(t, err)
	_, err = x.Insert(
		&teamBeforeSelfMigration372{OrgID: 1, Name: "Team", LowerName: "team"},
		&teamBeforeSelfMigration372{OrgID: 1, Name: "Team", LowerName: "team"},
	)
	require.NoError(t, err)
	_, err = x.Insert(&actionRunnerBeforeSelfMigration373{ID: 1, Name: "self-runner"})
	require.NoError(t, err)
	_, err = x.Insert(&actionTaskBeforeSelfMigration373{ID: 1, RunnerID: 1})
	require.NoError(t, err)

	require.NoError(t, Migrate(t.Context(), x))

	version := new(Version)
	found, err := x.ID(1).Get(version)
	require.NoError(t, err)
	require.True(t, found)
	assert.EqualValues(t, 391, version.Version)

	var teams []teamBeforeSelfMigration372
	require.NoError(t, x.Asc("id").Find(&teams))
	require.Len(t, teams, 2)
	assert.Equal(t, "team", teams[0].LowerName)
	assert.Equal(t, "team-2", teams[1].LowerName)

	var runnerNames []string
	require.NoError(t, x.Table("action_task").Cols("runner_name").Find(&runnerNames))
	assert.Equal(t, []string{"self-runner"}, runnerNames)
}

func TestUpgradeSelfDatabaseFrom374(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Version))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	prepareSelfMigrationTables(t, x)
	_, err := x.Insert(&Version{Version: 374})
	require.NoError(t, err)
	_, err = x.Table("codespace").Insert(map[string]any{
		"uuid": "12345678-1234-4234-8234-123456789012", "user_id": 1, "repo_id": 1,
		"ref_name": "main", "environment_tag": "standard", "dev_container_content": `{}`, "status": "stopped",
	})
	require.NoError(t, err)

	require.NoError(t, Migrate(t.Context(), x))
	version, err := GetCurrentDBVersion(x)
	require.NoError(t, err)
	assert.EqualValues(t, 391, version)
	count, err := x.Table("codespace").Count()
	require.NoError(t, err)
	assert.Zero(t, count)

	newInstance := &codespace_model.Codespace{UserID: 1, RepoID: 1, Status: codespace_model.StatusCreating, DevContainerContent: `{}`, SecretsEncrypted: "new-instance-ciphertext"}
	_, err = x.Insert(newInstance)
	require.NoError(t, err)
	newToken := &codespace_model.GiteaToken{CodespaceID: newInstance.ID, TokenHash: "new-token-hash", TokenSalt: "salt", TokenLastEight: "12345678", TokenEncrypted: "ciphertext"}
	_, err = x.Insert(newToken)
	require.NoError(t, err)
	require.NoError(t, Migrate(t.Context(), x))
	var loaded codespace_model.Codespace
	found, err := x.ID(newInstance.ID).Get(&loaded)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, *newInstance, loaded)
	var loadedToken codespace_model.GiteaToken
	found, err = x.ID(newInstance.ID).Get(&loadedToken)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, *newToken, loadedToken)

	tables := migrationtest.LoadTableSchemasMap(t, x)
	for _, bean := range []any{new(codespace_model.Codespace), new(codespace_model.UserSecret)} {
		model, err := x.TableInfo(bean)
		require.NoError(t, err)
		actual := tables[model.Name]
		require.NotNil(t, actual)
		assert.ElementsMatch(t, model.ColumnsSeq(), actual.ColumnsSeq())
		assert.Equal(t, model.Indexes, actual.Indexes)
	}
}

func TestUpgradeSelfDatabaseFrom374RetriesFailedSchemaChange(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Version))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	if x.Dialect().URI().DBType != schemas.SQLITE {
		t.Skip("SQLite view dependency exercises an interrupted DROP COLUMN")
	}
	prepareSelfMigrationTables(t, x)
	_, err := x.Insert(&Version{Version: 374})
	require.NoError(t, err)
	_, err = x.Exec("CREATE VIEW self_migration374_blocker AS SELECT uuid FROM codespace")
	require.NoError(t, err)
	require.Error(t, Migrate(t.Context(), x))
	version, err := GetCurrentDBVersion(x)
	require.NoError(t, err)
	assert.EqualValues(t, 374, version)
	_, err = x.Exec("DROP VIEW self_migration374_blocker")
	require.NoError(t, err)
	require.NoError(t, Migrate(t.Context(), x))
	version, err = GetCurrentDBVersion(x)
	require.NoError(t, err)
	assert.EqualValues(t, 391, version)
}

func TestUpgradeSelfDatabaseFrom390RetriesIndexCreation(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Version))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	if x.Dialect().URI().DBType != schemas.SQLITE {
		t.Skip("SQLite index names are shared across tables")
	}
	require.NoError(t, v29.AddPagesTables(t.Context(), x))
	_, err := x.Insert(&Version{Version: 390})
	require.NoError(t, err)
	_, err = x.Exec("CREATE INDEX IDX_pages_instance_site_repo_id ON pages_domain(txt_token)")
	require.NoError(t, err)
	require.ErrorContains(t, Migrate(t.Context(), x), "migration[390]")
	version, err := GetCurrentDBVersion(x)
	require.NoError(t, err)
	assert.EqualValues(t, 390, version)
	tables := migrationtest.LoadTableSchemasMap(t, x)
	require.NotNil(t, tables["pages_instance_site"].GetColumn("actual_tar_gz_sha256"))
	require.Contains(t, tables["pages_domain"].Indexes, "state")
	_, err = x.Exec("DROP INDEX IDX_pages_instance_site_repo_id")
	require.NoError(t, err)
	require.NoError(t, Migrate(t.Context(), x))
	version, err = GetCurrentDBVersion(x)
	require.NoError(t, err)
	assert.EqualValues(t, 391, version)
	assert.Contains(t, migrationtest.LoadTableSchemasMap(t, x)["pages_instance_site"].Indexes, "repo_id")
}
