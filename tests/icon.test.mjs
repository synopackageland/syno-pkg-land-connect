import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {decodePng} from './png.mjs';

// DSM window/desktop sizes plus Package Center's PACKAGE_ICON (64) and
// PACKAGE_ICON_256; the CLI's scaffold icon is one solid colour.
const SIZES=[16,24,32,48,64,72,256];
// Connect and Mobile each ship their own icon, rendered by scripts/icons.py.
const ICONS={Connect:'assets/icon',Mobile:'packages/mobile/assets/icon'};

for(const [name,dir] of Object.entries(ICONS)){
 for(const size of SIZES)test(`${name} icon_${size}.png is a ${size}px multi-colour render`,()=>{
  const {width,height,bpp,px}=decodePng(readFileSync(`${dir}/icon_${size}.png`));
  assert.deepEqual([width,height],[size,size]);
  const colours=new Set();
  for(let i=0;i<px.length;i+=bpp)colours.add(px.subarray(i,i+3).toString('hex'));
  assert.ok(colours.size>=3,`${colours.size} colours`);
  // Rounded tile: the corners stay transparent on DSM's light and dark backgrounds.
  assert.equal(bpp,4);
  assert.equal(px[3],0,'top-left corner is transparent');
 });

 test(`${name} icon source is the committed SVG`, () => {
  assert.match(readFileSync(`${dir}/icon.svg`,'utf8'),/<svg [^>]*viewBox="0 0 256 256"/);
 });
}

test('Mobile declares its own icon', () => {
 assert.match(readFileSync('packages/mobile/dsm-package.yaml','utf8'),/^icon: assets\/icon$/m);
 assert.notDeepEqual(readFileSync('packages/mobile/assets/icon/icon_256.png'),readFileSync('assets/icon/icon_256.png'));
});
