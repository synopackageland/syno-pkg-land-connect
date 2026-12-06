"""Check the Mobile installer and its unique ownership of /m on every CPU."""
import io
import json
import os
import subprocess
import tempfile
import tarfile
import unittest
from pathlib import Path

DIST = Path(__file__).resolve().parent / 'dist'


class MobileSpks(unittest.TestCase):
    def test_mobile_resources(self):
        for arch in ('x86_64', 'aarch64', 'armv7'):
            with self.subTest(arch=arch):
                inspection = json.loads((DIST / (arch + '-inspection.txt')).read_text())['data']
                self.assertTrue(inspection['dsm']['ok'])
                version = inspection['version']
                with tarfile.open(DIST / f'SynoPkgConnectMobile-{version}-{arch}.spk') as spk:
                    self.assertIn('os_min_ver="7.2-64570"', spk.extractfile('INFO').read().decode())
                    self.assertIn(b'/app/preinst', spk.extractfile('scripts/preinst').read())
                    self.assertEqual(spk.extractfile('scripts/app/preinst').read(),
                                     (DIST.parent / 'dsm-scripts/preinst').read_bytes())
                    resource = json.load(spk.extractfile('conf/resource'))
                    entries = resource['web-config']['nginx-static-config']['enable']
                    self.assertEqual(entries, [{'type': 'dsm', 'relpath': 'etc/short-paths-nginx.conf'}])
                    with tarfile.open(fileobj=io.BytesIO(spk.extractfile('package.tgz').read())) as pkg:
                        nginx = pkg.extractfile(entries[0]['relpath']).read().decode()
                        self.assertIn('location = /m {', nginx)
                        self.assertIn('location = /m/ {', nginx)
                        self.assertIn('/webman/3rdparty/SynoPkgConnectMobile/m/', nginx)
                        self.assertIn('ui/m/target.json', pkg.getnames())
                        self.assertTrue(any(n.endswith('/m/manifest.webmanifest') for n in pkg.getnames()))
                        self.assertFalse(any(n.startswith('daemon/') for n in pkg.getnames()))


    def test_old_connect_must_release_short_path_first(self):
        script = (DIST.parent / 'dsm-scripts/preinst').read_text()
        with tempfile.TemporaryDirectory() as directory:
            config = Path(directory) / 'old-config'
            message = Path(directory) / 'message'
            script = script.replace('/var/packages/SynoPkgConnect/target/etc/short-paths-nginx.conf', str(config))
            env = {**os.environ, 'SYNOPKG_TEMP_LOGFILE': str(message), 'SYNOPKG_DSM_LANGUAGE': 'cht'}
            for contents, code in [(None, 0), ('location = /other {', 0), ('location = /m {', 1)]:
                if contents is not None:
                    config.write_text(contents)
                self.assertEqual(subprocess.run(['sh', '-c', script], env=env).returncode, code)
            self.assertIn('請先升級 Syno Connect Center', message.read_text())


if __name__ == '__main__':
    unittest.main()
