<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {AppRoot,Button} from '@synopackageland/ui'
import {createClient,type Context} from '@synopackageland/sdk'
import PhoneSection from '../components/phone/PhoneSection.vue'
import {usePhoneHome} from '../connect/phoneHome'
import {useDsmAccess} from '../connect/dsmAccess'
import type {RelayStatus} from '../connect/topology'
import type {ConnectionStatus} from '../context'
import {translate,uiLocale} from '../i18n'

const props=defineProps<{ctx:Context}>()
const ready=ref(false), error=ref(''), loading=ref(false)
const connections=ref<Record<string,ConnectionStatus>>({}), workers=ref<RelayStatus>(), refreshes=ref(0)
const connect=createClient({endpoint:'/webman/3rdparty/SynoPkgConnect/cgi/api.cgi',token:()=>props.ctx.files?.token?.()})
const dsm=useDsmAccess(props.ctx, refreshes)
const phone=usePhoneHome({ctx:{...props.ctx,call:connect.call},connections,refreshes}, workers, ()=>({
 quickconnect:dsm.value.quickconnect?.url, ddns:dsm.value.ddns.flatMap(r=>r.url?[r.url]:[]),
}))
async function refresh(){
 loading.value=true
 try{
  await props.ctx.call('app.status')
  ready.value=true
  error.value=''
  // Each source is optional. Mobile works with the current DSM origin on its own.
  const [status,relay]=await Promise.all([
   connect.call<ConnectionStatus>('connection.status').catch(()=>undefined),
   connect.call<RelayStatus>('apps.workersstatus').catch(()=>undefined),
  ])
  connections.value=Object.fromEntries((status?.connections??(status?[status]:[])).map(c=>[c.provider,c]))
  workers.value=relay
  refreshes.value++
 }catch(e){ready.value=false;error.value=String((e as Error)?.message||e)}
 finally{loading.value=false}
}
onMounted(refresh)
</script>
<template>
 <AppRoot :locale="uiLocale(ctx.locale)" style="height:100%;overflow:auto">
  <main class="mobile-home">
   <header><h1>Syno Connect Mobile</h1><Button :disabled="loading" @click="refresh">{{translate(ctx.locale,'ux.refresh')}}</Button></header>
   <p v-if="error" role="alert">{{error}}</p>
   <PhoneSection v-if="ready" :locale="ctx.locale" :routes="phone.routes.value" :route="phone.route.value" :open="phone.open.value" @pick="phone.pick" @update:open="phone.setOpen" />
  </main>
 </AppRoot>
</template>
<style scoped>
.mobile-home{padding:var(--ui-space-5);max-width:1200px;margin:auto}
.mobile-home header{padding-bottom:var(--ui-space-3);display:flex;align-items:center;justify-content:space-between;gap:1rem}
.mobile-home h1{font-size:1.2rem;font-weight:600}
</style>
