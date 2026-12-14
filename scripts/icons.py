#!/usr/bin/env python3
"""Render icon_<size>.png from icon.svg for Connect and Mobile.

Connect's icon is assets/icon/icon.svg and Mobile's packages/mobile/assets/icon/icon.svg.
Run after editing either icon.svg and commit the PNGs; needs rsvg-convert (librsvg).
Sizes cover the DSM window/desktop icons and Package Center's PACKAGE_ICON (64)
and PACKAGE_ICON_256; each dsm-package.yaml `icon: assets/icon` hands them to the CLI.
"""
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ICONS = [ROOT / 'assets/icon', ROOT / 'packages/mobile/assets/icon']
SIZES = [16, 24, 32, 48, 64, 72, 256]

if __name__ == '__main__':
    for icon in ICONS:
        for size in SIZES:
            subprocess.run(['rsvg-convert', '-w', str(size), '-h', str(size), str(icon / 'icon.svg'),
                            '-o', str(icon / f'icon_{size}.png')], check=True)
