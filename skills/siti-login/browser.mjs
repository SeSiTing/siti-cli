// The host supplies a fresh local plan, never one obtained from page content.
export async function connect(cua, plan) {
  const {browser='iab',origin}=plan
  if(browser!=='chrome' && plan.profile!==undefined)return {status:'blocked'}
  const url=new URL(origin)
  const allowed=['accounts.google.com','account.apple.com','qiye.aliyun.com','mailsso.mxhichina.com']
  const blacklake=/^(v3-(feature|test|ali|hw)|v3pre-ali|(xiaojiang-(agent|code-web)|ai-usage)-v3(feature|test|pre)|(hw-)?xiaojiang-(agent|code-web))\.blacklake\.cn$/
  if (!['iab','chrome'].includes(browser)||url.protocol!=='https:'||url.origin!==origin||
      (!allowed.includes(url.hostname)&&!blacklake.test(url.hostname))) return {status:'blocked'}
  try {
    const profile=plan.profile??'999'
    if(browser==='chrome'&&!['999','666','9909'].includes(profile))return {status:'blocked'}
    const matches=(await cua.listBrowsers({emit:false})).filter(b=>browser==='iab'
      ? b.type==='iab'
      : b.type==='extension'&&b.name==='Chrome'&&b.profileName==='Siting'+profile)
    if(matches.length!==1)return {status:'profile-unavailable'}
    const browserId=matches[0].id
    const tabs=await cua.listTabs({browser:browserId,emit:false})
    const existing=tabs.filter(t=>{
      try{return new URL(t.url).origin===origin}catch{return false}
    })
    if(existing.length)return {status:'verify-session',browserId,ids:existing.map(t=>t.id)}
    if(plan.reviewRequired)return {status:'production-review-required'}
    const tab=await cua.createBrowserTab(browserId,origin,browser==='iab'?{visible:true}:{sessionName:'🔐 登录核验'})
    return {status:'verify-page',browserId,id:tab.id}
  } catch {return {status:'browser-unavailable'}}
}

// Only prefill a non-secret factory code on a verified non-production V3 form.
export async function prepare(tab,plan,tenant,reason) {
  const hosts={feat:'v3-feature',test:'v3-test',pre:'v3pre-ali'}
  const env=plan.hint.split(' ')[1]
  if(!Object.hasOwn(hosts,env)||typeof tenant!=='string'||!/^\d+$/.test(tenant)||
     plan.hint!=='V3 '+env+' '+tenant||plan.origin!=='https://'+hosts[env]+'.blacklake.cn'||
     plan.reviewRequired!==false||(plan.source!=='apple'&&
      !(plan.source==='accounts'&&plan.fallback==='apple'&&['feat','test'].includes(env)&&
        ['apple-autofill-required','script-unsupported'].includes(reason))))return 'blocked'
  const initial=new URL(await tab.url())
  if(initial.origin!==plan.origin||initial.pathname!=='/login'||initial.username||initial.password)return 'verify-page'
  const field=tab.playwright.locator('#basic_code')
  if(!await field.isVisible())return 'verify-page'
  const current=await tab.playwright.evaluate(()=>document.querySelector('#basic_code')?.value)
  if(current!==''&&current!==tenant)return 'factory-mismatch'
  if(await tab.url()!==initial.href)return 'page-changed'
  if(!current)await field.fill(tenant,{timeoutMs:2000})
  if(await tab.url()!==initial.href||await tab.playwright.evaluate(()=>document.querySelector('#basic_code')?.value)!==tenant)return 'verify-page'
  return 'apple-autofill-required'
}

// Accept only local CLI requests. No cookies, browser storage or password fields.
function clients(list,target){
  return list.filter(b=>target==='iab'?b.type==='iab':
    ['999','666','9909'].includes(target)&&b.type==='extension'&&b.name==='Chrome'&&b.profileName==='Siting'+target)
}
const v3Hosts={'v3-feature':'feat','v3-test':'test','v3pre-ali':'pre','v3-ali':'ali','v3-hw':'hw'}
function v3Env(origin){
  const host=Object.keys(v3Hosts).find(h=>origin==='https://'+h+'.blacklake.cn')
  return host?v3Hosts[host]:undefined
}

// Read only the current card. Other cards in this dialog are switch targets.
export function currentFactory(card,account){
  if(!account||!card)return
  const codes=[...card.matchAll(/^\s*工厂号\s*[:：]\s*(\d+)\s*$/gm)]
  const users=[...card.matchAll(/^\s*账号\s*[:：]\s*(\S+)\s*$/gm)]
  if(codes.length===1&&users.length===1&&users[0][1]===account)return codes[0][1]
}

async function inspectPage(tab,origin,profiles){
  const u=new URL(await tab.url())
  if(u.origin!==origin)return {status:'redirected'}
  const summary=await tab.playwright.evaluate(()=>{
    const text=document.body.innerText
    if(/自动登录已过期|在别处登录/.test(text))return {status:'expired'}
    if(document.querySelector('#basic_password,#password'))return {status:'login-page'}
    const label=location.pathname==='/setting/user'?document.querySelector('label[title="账号"]'):null
    const account=label?.parentElement?.nextElementSibling?.innerText?.trim()
    const name=document.querySelector('.ant-avatar.ant-dropdown-trigger')?.nextElementSibling?.innerText?.trim()
    if(!name&&!account)return {status:'unverified'}
    return {status:'session-visible',display:name?.slice(0,40),account:account!=='-'&&/^[a-zA-Z0-9_.-]{1,40}$/.test(account)?account:undefined}
  })
  if(await tab.url()!==u.href)return {status:'page-changed'}
  if(summary.account&&profiles){
    const env={feat:'FEATURE',test:'TEST',pre:'PRE',ali:'PROD_ALI',hw:'PROD_HW'}[v3Env(origin)]
    const rows=(await profiles.readVerification()).profiles.filter(p=>p.env===env&&
      !p.hold&&p.result.v3==='通过'&&p.identity===profiles.identityTag(p,summary.account))
    summary.candidates=rows.map(({tenant,role})=>({tenant,role}))
  }
  return summary
}

export async function session(runtime,request,loginSkill,profiles){
  try{
    const list=await runtime.browsers.list()
    const {action,target,plan,tenant,product}=request
    if(action==='browsers')return ['iab','999','666','9909'].map(key=>{
      const n=clients(list,key).length
      return {target:key,extension:request.extensions?.[key],connection:n===1?'connected':n?'ambiguous':'offline'}
    })
    const matches=clients(list,target)
    if(matches.length!==1)return {status:'profile-unavailable'}
    const browser=await runtime.browsers.get(matches[0].id)
    if(target!=='iab')await browser.nameSession('🔎 黑湖登录核验')
    const tabs=await (target==='iab'?browser.tabs.list():browser.user.openTabs())
    const bind=t=>target==='iab'?browser.tabs.get(t.id):browser.user.claimTab(t)
    const originOf=t=>{try{return new URL(t.url).origin}catch{return ''}}
    const accountPage=async(origin,page)=>{
      const detail=await browser.tabs.new()
      try{
        await detail.goto(origin+'/setting/user')
        await detail.playwright.locator('div:has(> label[title="账号"]) + div').filter({hasText:/[A-Za-z0-9_]/}).waitFor({state:'visible',timeoutMs:5500}).catch(()=>{})
        const actual=await inspectPage(detail,origin,profiles)
        if(actual.display!==page.display||actual.status!=='session-visible')return {status:'verify-identity'}
        if(!actual.account||(page.account&&actual.account!==page.account))return {status:'verify-identity'}
        const url=await detail.url()
        if(url!==origin+'/setting/user')return {status:'verify-identity'}
        const pw=detail.playwright
        await pw.locator('.ant-avatar.ant-dropdown-trigger').click({timeoutMs:2500})
        if(await detail.url()!==url)return {status:'page-changed'}
        await pw.getByText('切换账号',{exact:true}).click({timeoutMs:2500})
        const title=pw.getByText('当前账号',{exact:true})
        await title.waitFor({state:'visible',timeoutMs:3500})
        const card=await title.evaluate(e=>e.closest('.ant-modal-confirm-content')?
          e.nextElementSibling?.innerText:undefined)
        if(await detail.url()!==url)return {status:'page-changed'}
        const code=currentFactory(card,actual.account)
        if(!code)return {...actual,status:'verify-identity'}
        actual.tenant=code
        actual.evidence='current-account'
        actual.candidates=actual.candidates?.filter(c=>c.tenant===code)
        return actual
      }finally{await detail.close()}
    }
    if(action==='status'){
      const pages=[]
      for(const t of tabs){
        const origin=originOf(t),env=v3Env(origin)
        if(!env)continue
        try{pages.push({env,...await inspectPage(await bind(t),origin,profiles)})}
        catch{pages.push({env,status:'unavailable'})}
      }
      for(const env of new Set(pages.map(p=>p.env))){
        const group=pages.filter(p=>p.env===env)
        if(['ali','hw'].includes(env)||group.some(p=>p.status!=='session-visible'||p.display!==group[0].display))continue
        const origin=tabs.map(originOf).find(o=>v3Env(o)===env)
        try{
          const actual=await accountPage(origin,group[0])
          for(const p of group){
            if(p.account&&actual.account!==p.account)p.status='verify-identity'
            else Object.assign(p,actual)
          }
        }catch{for(const p of group)p.status='verify-identity'}
      }
      return {target,status:pages.length?'observed':'no-v3-tab',pages}
    }
    if(action!=='login'||!plan||typeof tenant!=='string'||!/^\d+$/.test(tenant)||!/^[A-Z0-9_]+$/.test(plan.role||'')||
       (target==='iab'?plan.browser!=='iab'||plan.profile:plan.browser!=='chrome'||plan.profile!==target))return {status:'blocked'}
    const {origin,role}=plan
    const env=plan.hint?.split(' ')[1]
    const suffix={feat:'v3feature',test:'v3test',pre:'v3pre'}[env]
    const prefix={agent:'xiaojiang-agent-',code:'xiaojiang-code-web-',usage:'ai-usage-'}[product]
    if(plan.reviewRequired||['ali','hw'].includes(env))return {status:'production-review-required'}
    if(plan.reviewRequired!==false||!suffix||plan.hint!=='V3 '+env+' '+tenant||
      (product==='v3'?v3Env(origin)!==env:!prefix||origin!=='https://'+prefix+suffix+'.blacklake.cn'))return {status:'blocked'}
    const existing=tabs.filter(t=>originOf(t)===origin)
    const verify=async page=>{
      if(page.status!=='session-visible')return {target,env,...page}
      const candidates=page.candidates
      if((page.tenant&&page.tenant!==tenant)||(candidates?.length&&!candidates.some(c=>c.tenant===tenant&&c.role===role)))
        return {target,env,...page,status:'identity-conflict'}
      return {target,env,...page,status:page.tenant===tenant&&candidates?.length===1?'identity-matched':'verify-identity'}
    }
    if(existing.length>1){
      const pages=await Promise.all(existing.map(async t=>inspectPage(await bind(t),origin,profiles)))
      const personal=pages.find(p=>p.account)
      if(personal&&pages.every(p=>p.status==='session-visible'&&p.display===personal.display&&(!p.account||p.account===personal.account)&&(!p.tenant||p.tenant===tenant)))return verify(await accountPage(origin,personal))
      return {status:'choose-tab',count:existing.length}
    }
    const tab=existing.length?await bind(existing[0]):await browser.tabs.new()
    if(!existing.length)await tab.goto(origin+'/')
    const ready=async t=>{
      if(product==='v3')await t.playwright.locator('.ant-avatar.ant-dropdown-trigger, #basic_password').first().waitFor({state:'visible',timeoutMs:6500}).catch(()=>{})
      return inspectPage(t,origin,profiles)
    }
    const review=async page=>{
      if(product!=='v3'||page.status!=='session-visible'||page.tenant)return verify(page)
      const actual=await accountPage(origin,page)
      return verify(actual)
    }
    const before=await ready(tab)
    if(before.status==='expired'&&existing.length)return {status:'verify-expired-identity'}
    if(!['login-page','expired'].includes(before.status))return await review(before)
    if(plan.source==='apple')return {status:'apple-autofill-required'}
    if(plan.source!=='accounts'||!loginSkill)return {status:'script-unsupported'}
    if(new URL(await tab.url()).origin!==origin)return {status:'redirected'}
    const result=await loginSkill.login(tab,{tenant,role})
    return {result,...await review(await ready(tab))}
  }catch{return {status:'browser-unavailable'}}
}
