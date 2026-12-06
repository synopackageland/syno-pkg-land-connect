import {createApp} from 'vue'
import type {Context} from '@synopackageland/sdk'
import '@synopackageland/ui/themes/dsm7-embedded.css'
import MobileHome from './MobileHome.vue'

export function mount(root:HTMLElement,ctx:Context) {
 const app=createApp(MobileHome,{ctx})
 app.mount(root)
 return {unmount:()=>app.unmount()}
}
