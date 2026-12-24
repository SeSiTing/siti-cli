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
