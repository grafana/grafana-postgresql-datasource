import { expect, test } from '@grafana/plugin-e2e';

const isCloudRun = !!process.env.GRAFANA_URL;

test.describe('~/.pgpass with forward_host_env_vars', () => {
  test.beforeEach(() => {
    test.skip(isCloudRun, 'Depends on local provisioned data sources that are not available on Cloud.');
  });

  test('should pass health check with the password from ~/.pgpass', async ({
    readProvisionedDataSource,
    gotoDataSourceConfigPage,
    page,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name: 'postgresql-pgpass' });
    const configPage = await gotoDataSourceConfigPage(ds.uid);

    await page.getByRole('button', { name: /save.*test/i }).click();
    await expect(configPage).toHaveAlert('success');
  });
});
