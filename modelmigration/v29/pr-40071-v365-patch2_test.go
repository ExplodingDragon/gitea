// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"strings"
	"testing"

	"gitea.dev/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdatePagesDeploymentSchema(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(pagesDomain), new(pagesInstanceSite))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}

	digests := []string{strings.Repeat("a", 64), strings.Repeat("b", 64), ""}
	for i, digest := range digests {
		_, err := x.Insert(&pagesInstanceSite{InstanceID: int64(i + 1), RepoID: 1, ActualTarGzSHA256: digest})
		require.NoError(t, err)
	}
	before := migrationtest.LoadTableSchemasMap(t, x)
	require.Contains(t, before["pages_domain"].Indexes, "state_repo")
	require.Contains(t, before["pages_instance_site"].Indexes, "repo_instance")
	require.NoError(t, UpdatePagesDeploymentSchema(t.Context(), x))
	require.NoError(t, UpdatePagesDeploymentSchema(t.Context(), x))

	after := migrationtest.LoadTableSchemasMap(t, x)
	domain, site := after["pages_domain"], after["pages_instance_site"]
	assert.Nil(t, site.GetColumn("actual_tar_gz_sh_a256"))
	assert.Equal(t, before["pages_instance_site"].PrimaryKeys, site.PrimaryKeys)
	assert.NotContains(t, site.Indexes, "repo_instance")
	assert.NotContains(t, domain.Indexes, "state_repo")
	require.Contains(t, site.Indexes, "repo_id")
	require.Contains(t, domain.Indexes, "state")
	assert.Equal(t, []string{"repo_id"}, site.Indexes["repo_id"].Cols)
	assert.Equal(t, []string{"state"}, domain.Indexes["state"].Cols)
	for _, name := range []string{"repo_state", "host", "txt_last_check"} {
		assert.Equal(t, before["pages_domain"].Indexes[name], domain.Indexes[name], name)
	}
	var actual []string
	require.NoError(t, x.Table("pages_instance_site").Asc("instance_id").Cols("actual_tar_gz_sha256").Find(&actual))
	assert.Equal(t, digests, actual)
}
