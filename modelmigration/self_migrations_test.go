// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package modelmigration

import (
	"testing"

	"gitea.dev/modelmigration/base"
	"gitea.dev/modelmigration/migrationtest"
	"gitea.dev/modelmigration/v29"
	codespace_model "gitea.dev/models/codespace"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func prepareSelfDatabaseBefore374(t *testing.T, x base.EngineMigration) {
	t.Helper()
	require.NoError(t, v29.AddCodespaceTables(t.Context(), x))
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
}

func TestUpgradeSelfDatabaseFrom375(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Version))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	prepareSelfDatabaseBefore374(t, x)
	require.NoError(t, v29.ResetLegacyCodespaceInstancesAndUpdateSchema(t.Context(), x))
	require.NoError(t, v29.AddPagesTables(t.Context(), x))
	_, err := x.Insert(&Version{Version: 375})
	require.NoError(t, err)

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
		"pages_version":                        {"repo_id": 1, "tar_gz_sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "origin_type": "upload", "created_unix": 123},
		"pages_instance":                       {"root_url": "https://pages.example.test", "token_hash": "pages-token"},
		"pages_domain":                         {"repo_id": 1, "host": "site.example.test", "txt_token": "txt-token", "state": "active", "txt_result": "valid", "created_unix_nano": 123},
		"pages_instance_site":                  {"instance_id": 1, "repo_id": 1, "config_applied": true, "default_published": true},
		"user_setting":                         {"user_id": 1, "setting_key": "unrelated-setting", "setting_value": "preserved"},
	} {
		_, err := x.Table(table).Insert(row)
		require.NoError(t, err, table)
		preserved[table], err = x.Query("SELECT * FROM " + table)
		require.NoError(t, err, table)
	}
	preserved["codespace_dev_container_template"], err = x.Query("SELECT * FROM codespace_dev_container_template")
	require.NoError(t, err)
	for table, row := range map[string]map[string]any{
		"action_run":          {"raw_concurrency": "run-group"},
		"action_run_job":      {"raw_concurrency": "job-group"},
		"attachment":          {"uuid": "existing-attachment"},
		"action_runner_token": {"owner_id": 7, "repo_id": 1, "is_active": true},
	} {
		_, err := x.Table(table).Insert(row)
		require.NoError(t, err, table)
	}
	before := migrationtest.LoadTableSchemasMap(t, x)
	assert.Nil(t, before["attachment"].GetColumn("hash_sha256"))
	assert.Nil(t, before["action_run"].GetColumn("workflow_ref"))
	assert.Contains(t, before, "repo_archiver")
	assert.NotContains(t, before, "pull_merge_queue_entry")

	for _, phase := range []string{"upgrade", "restart"} {
		require.NoError(t, Migrate(t.Context(), x), phase)
		version, err := GetCurrentDBVersion(x)
		require.NoError(t, err)
		assert.EqualValues(t, 382, version, phase)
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
	for table := range preserved {
		assert.Equal(t, before[table].ColumnsSeq(), after[table].ColumnsSeq(), table)
		assert.Equal(t, before[table].Indexes, after[table].Indexes, table)
	}
}

func TestUpgradeSelfDatabaseFrom372(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0,
		new(Version),
		new(teamBeforeSelfMigration372),
		new(actionTaskBeforeSelfMigration373),
		new(actionRunnerBeforeSelfMigration373),
	)
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	prepareSelfDatabaseBefore374(t, x)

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
	assert.EqualValues(t, 382, version.Version)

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
	prepareSelfDatabaseBefore374(t, x)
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
	assert.EqualValues(t, 382, version)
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
	prepareSelfDatabaseBefore374(t, x)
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
	assert.EqualValues(t, 382, version)
}
