import {resolve} from 'node:path';
import {writeThirdPartyNotices} from '@synopackageland/templates/notices';
writeThirdPartyNotices(resolve('frontend'), resolve('packages/mobile/dist/ui/LICENSES'), {ui:true});
