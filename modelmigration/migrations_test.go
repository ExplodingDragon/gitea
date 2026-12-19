// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package modelmigration

import (
	"testing"

	"gitea.dev/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrations(t *testing.T) {
	defer test.MockVariableValue(&preparedMigrations)()
	preparedMigrations = []*migration{
		{idNumber: 70},
		{idNumber: 71},
	}
	assert.EqualValues(t, 72, calcDBVersion(preparedMigrations))
	assert.EqualValues(t, 72, ExpectedDBVersion())

	assert.EqualValues(t, 71, migrationIDNumberToDBVersion(70))

	assert.Equal(t, []*migration{{idNumber: 70}, {idNumber: 71}}, getPendingMigrations(70, preparedMigrations))
	assert.Equal(t, []*migration{{idNumber: 71}}, getPendingMigrations(71, preparedMigrations))
	assert.Equal(t, []*migration{}, getPendingMigrations(72, preparedMigrations))
}

func TestSelfMigrationTail(t *testing.T) {
	defer test.MockVariableValue(&preparedMigrations, nil)()
	migrations := prepareMigrationTasks()

	const target = 391
	assert.EqualValues(t, target, calcDBVersion(migrations))
	for version := int64(372); version < target; version++ {
		pending := getPendingMigrations(version, migrations)
		require.Len(t, pending, int(target-version))
		assert.Equal(t, version, pending[0].idNumber)
	}
	for version, description := range map[int64]string{
		372: "Add unique index for team name",
		373: "Add runner_name to action_task",
		374: "Reset legacy Codespace instances and update schema",
		375: "Change raw_concurrency of action_run and action_run_job to TEXT on MSSQL",
		381: "Drop repo_archiver table",
		382: "Add OAuth2 device flow support",
		389: "Move latest_release_id into the releases unit config",
		390: "Rename Pages deployment digest and update lookup indexes",
	} {
		assert.Equal(t, description, getPendingMigrations(version, migrations)[0].description)
	}
	assert.Empty(t, getPendingMigrations(target, migrations))
}
