# Upgrading Postgres to a new major version

Development, tests and backups use the same major version as production. The version is set in:

- `docker-compose.yml` (image, and the volume name, because a data directory only works with one major version)
- `src/testutil/database.go`
- `.github/workflows/db-backup.yml`, which fails if production runs a different version
- `.github/workflows/db-restore-test.yml` (default version)

The production version is shown in Railway under the Postgres service > Database > Config. Don't change it by editing the image tag, neither in the dashboard nor in `.railway/railway.go`. That doesn't migrate the data, and Postgres will most likely refuse to start. Railway's [major version upgrade](https://docs.railway.com/databases/postgresql-major-upgrade) runs `pg_upgrade` instead.

## 1. Test the app against the new version

Change the version in the places above in a pull request, but don't merge it yet. CI then runs all tests, including the migrations and browser tests, against the new version.

## 2. Test with production data

Run the "Database Restore Test" workflow with the new version, on the branch from step 1. It restores the latest backup from S3 into the new version and starts the app against it. It also runs weekly with the current version, to prove that the backups can be restored.

If it fails, the log doesn't say why, because it is public and Postgres errors can contain data. Run it locally instead, and delete both files afterwards:

```sh
aws s3 cp "s3://$BACKUP_S3_BUCKET/db-backups/$FILENAME" backup.sql.gz
ERROR_LOG=restore-errors.log scripts/test-backup-restore.sh backup.sql.gz 18
```

## 3. Rehearse the Railway upgrade on a copy

Steps 3 and 4 are manual, because the upgrade is not available in Railway's Infrastructure as Code, CLI or public API. This step is optional, and creating a backup by hand requires Railway's Pro plan.

1. Postgres service > Backups: create a backup, then choose "Restore into new service" in its menu and deploy the staged copy. Production is not touched.
2. In the copy, open Database > Config > Major Version Upgrade. Resolve everything the check reports, then run the upgrade.
3. Check that the copy starts, and compare some row counts with production.
4. Delete the copy and its volume.

## 4. Upgrade production

1. Run the "Database Backup" workflow, so that there is a backup outside of Railway.
2. Run the same Major Version Upgrade on the production service. The app is unavailable for a few minutes.
3. Check the app, then merge the pull request from step 1 and run the "Database Backup" workflow again.

If something is wrong, Railway offers "Revert and discard changes" for 30 days. It restores the backup from before the upgrade, so everything written since then is lost.
