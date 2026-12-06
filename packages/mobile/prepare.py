"""Build the DSM window and install the checked phone web export for Mobile."""
import shutil
import subprocess
import sys
from pathlib import Path

PACKAGE = Path(__file__).resolve().parent
ROOT = PACKAGE.parents[1]
sys.path.insert(0, str(ROOT / 'scripts'))
from mobile_web import install

if __name__ == '__main__':
    subprocess.run(['pnpm', 'exec', 'vite', 'build', '--mode', 'mobile'], cwd=ROOT / 'frontend', check=True)
    dest = PACKAGE / 'dist/ui'
    install(dest)
    subprocess.run(['node', 'scripts/mobile-notices.mjs'], cwd=ROOT, check=True)
    shutil.copyfile(ROOT / 'vendor/mobile-web-THIRD_PARTY.md', dest / 'LICENSES/mobile-web-THIRD_PARTY.md')
