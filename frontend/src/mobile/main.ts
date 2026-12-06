import {createApp} from 'vue'
import type {Context} from '@synopackageland/sdk'
import '@synopackageland/ui/themes/dsm7-embedded.css'
import MobileHome from './MobileHome.vue'

export function mount(root:HTMLElement,ctx:Context) {
 const app=createApp(MobileHome,{ctx})
 app.config.idPrefix=`SynoPkgConnectMobile-${crypto.getRandomValues(new Uint32Array(3)).join('-')}`
 app.mount(root)
 return {unmount:()=>app.unmount()}
}
