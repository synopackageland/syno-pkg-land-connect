// Reuse the pinned templates package's notice generator; no invented license text.
import {copyFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {writeThirdPartyNotices} from '@synopackageland/templates/notices';
writeThirdPartyNotices(resolve('frontend'),resolve('frontend/dist/LICENSES'),{ui:true});

copyFileSync(resolve('LICENSES/gorilla-websocket-BSD-2-Clause.txt'), resolve('frontend/dist/LICENSES/gorilla-websocket-BSD-2-Clause.txt'));

copyFileSync(resolve('LICENSES/hostc-Apache-2.0.txt'), resolve('frontend/dist/LICENSES/hostc-Apache-2.0.txt'));
copyFileSync(resolve('relay/worker/NOTICE'), resolve('frontend/dist/LICENSES/hostc-NOTICE.txt'));
