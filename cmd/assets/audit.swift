import AppKit
import ApplicationServices
typealias E=AXUIElement
func get(_ e:E,_ k:String)->CFTypeRef?{var o:CFTypeRef?;AXUIElementCopyAttributeValue(e,("AX"+k) as CFString,&o);return o}
func str(_ e:E,_ k:String)->String{get(e,k) as? String ?? ""}
func kids(_ e:E)->[E]{get(e,"Children") as? [E] ?? []}
func role(_ e:E)->String{str(e,"Role")}
func id(_ e:E)->String{str(e,"Identifier")}
func walk(_ e:E)->[E]{var seen=Set<E>();func visit(_ e:E,_ depth:Int)->[E]{guard depth<18 && seen.count<450 && seen.insert(e).inserted else{return []};if ["AXOutline","AXTextField","AXTextArea","AXStaticText","AXRow"].contains(role(e)){return [e]};return [e]+kids(e).flatMap{visit($0,depth+1)}};return visit(e,0)}
func fail(_ s:String)->Never{print(s);exit(1)}
guard let app=NSRunningApplication.runningApplications(withBundleIdentifier:"com.apple.Passwords").first else{fail("closed")}
let root=AXUIElementCreateApplication(app.processIdentifier)
func nodes()->[E]{guard let w=(get(root,"Windows") as? [E])?.first(where:{walk($0).contains{role($0)=="AXOutline"}}) else{fail("no window")};return walk(w)}
func field(_ key:String)->E?{nodes().first{id($0)==key}}
func select(_ row:E){
 guard AXUIElementSetAttributeValue(row,kAXSelectedAttribute as CFString,kCFBooleanTrue) == .success else{fail("selection stopped")}
}
func list()->[E]{
 guard let o=nodes().last(where:{role($0)=="AXOutline"}),!kids(o).isEmpty else{fail("locked or filtered")}
 return kids(o).filter{role($0)=="AXRow"}
}
func pair(_ e:E)->[String]{kids(e).flatMap(kids).filter{role($0)=="AXStaticText"}.map{str($0,"Value")}}
let rows=list(),base=rows.map(pair)
guard !base.isEmpty,base.allSatisfy({$0.count==2}) else{fail("size changed")}
let prior=rows.first{get($0,"Selected") as? Bool==true}
var groups=[String:Int](),output=[[String]]()
func scan(){
 defer{if let r=prior{select(r)}}
 for (i,r) in rows.enumerated(){
 let label=base[i][0],user=base[i][1]
 let name = label.range(of:"^(Apple( 美区)? [0-9]{3,4}( 登录| 多站)?|Google [0-9]{3,4}|阿里邮箱 [A-Z]{2}( SSO| 网页)?|V3 (feat|test|ali|hw|pre)( [0-9]{5,10})?)$",options:.regularExpression) != nil ? label : "已隐藏"
 guard !nodes().contains(where:{id($0)=="SaveButton" || role($0)=="AXSheet" || id($0)=="touchid" || (str($0,"Subrole")=="AXSearchField" && !str($0,"Value").isEmpty)}) else{fail("busy")}
 select(r);usleep(155000)
 var n=nodes()
 func match()->Bool{n.contains{id($0)=="TitleField" && str($0,"Value")==label} && n.contains{id($0)=="UserNameField" && str($0,"Value")==user}}
 if !match(){usleep(130000);n=nodes()}
 guard !n.contains(where:{id($0)=="touchid" || id($0)=="SaveButton" || role($0)=="AXSheet"}) else{fail("locked/busy")}
 var flags=Set<String>(),group=0
 if match(){
 for el in n where role(el)=="AXStaticText" && !id(el).contains("Field"){
 for k in ["Value","Description"]{
 let t=str(el,k)
 if t.contains("已泄露") || t.contains("数据泄露") {flags.insert("泄露")}
 if t.contains("重复使用") || t.contains("多次使用"){flags.insert("复用")}
 if t.contains("容易猜") || t.contains("弱密码"){flags.insert("弱密码")}
 }}
 let site=n.first{id($0)=="WebsiteField"}.map{str($0,"Value")} ?? ""
 if !site.isEmpty && !user.isEmpty && !site.contains("及其他") && !site.contains(" 等") && !site.contains("…"){
 let key=site+"\u{0}"+user
 if groups[key]==nil{groups[key]=i+1}
 group=groups[key]!
 }
 if flags.isEmpty{flags.insert("未识别警告")}
 }else{flags.insert(n.contains{id($0)=="PasswordField"} ? "未核实":"系统项待核实")}
 output.append([String(i+1),name,flags.sorted().joined(separator:"、"),String(group)])
 }
}
scan()
guard list().map(pair)==base else{fail("changed")}
FileHandle.standardOutput.write(try JSONEncoder().encode(output))
