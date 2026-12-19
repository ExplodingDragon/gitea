// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"context"
	"errors"

	"gitea.dev/modelmigration/base"
	"gitea.dev/modules/setting"

	"xorm.io/xorm/schemas"
)

func UpdatePagesDeploymentSchema(ctx context.Context, x base.EngineMigration) error {
	// Patch 1 let GonicMapper split SHA256 as sh_a256. DDL can commit before the version update.
	old, err := x.Dialect().IsColumnExist(x.DB(), ctx, "pages_instance_site", "actual_tar_gz_sh_a256")
	if err != nil {
		return err
	}
	if old {
		var rename string
		switch {
		case setting.Database.Type.IsMSSQL():
			rename = "EXEC sp_rename 'pages_instance_site.actual_tar_gz_sh_a256', 'actual_tar_gz_sha256', 'COLUMN'"
		case setting.Database.Type.IsMySQL():
			rename = "ALTER TABLE pages_instance_site CHANGE COLUMN actual_tar_gz_sh_a256 actual_tar_gz_sha256 VARCHAR(64) NOT NULL DEFAULT ''"
		default:
			rename = "ALTER TABLE pages_instance_site RENAME COLUMN actual_tar_gz_sh_a256 TO actual_tar_gz_sha256"
		}
		if _, err := x.Exec(rename); err != nil {
			return err
		}
	} else if renamed, err := x.Dialect().IsColumnExist(x.DB(), ctx, "pages_instance_site", "actual_tar_gz_sha256"); err != nil {
		return err
	} else if !renamed {
		return errors.New("pages_instance_site is missing the deployment digest column")
	}

	for _, change := range []struct{ table, oldIndex, column string }{
		{"pages_domain", "state_repo", "state"},
		{"pages_instance_site", "repo_instance", "repo_id"},
	} {
		indexes, err := x.Dialect().GetIndexes(x.DB(), ctx, change.table)
		if err != nil {
			return err
		}
		if indexes[change.column] == nil {
			idx := schemas.NewIndex(change.column, schemas.IndexType)
			idx.AddColumn(change.column)
			if _, err := x.Exec(x.Dialect().CreateIndexSQL(change.table, idx)); err != nil {
				return err
			}
		}
		if idx := indexes[change.oldIndex]; idx != nil {
			if _, err := x.Exec(x.Dialect().DropIndexSQL(change.table, idx)); err != nil {
				return err
			}
		}
	}
	return nil
}
