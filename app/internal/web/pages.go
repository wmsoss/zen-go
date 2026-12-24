package web

import "html/template"

// Shared chrome for public pages: light by default, dark toggle persisted.
const pageHead = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}} · zhong-er.com</title>
<meta name="description" content="{{.Desc}}">
<script>try{if(localStorage.getItem('ze-theme')==='dark')document.documentElement.dataset.theme='dark'}catch(e){}</script>
<style>
:root{--bg:#faf8f4;--ink:#1a1815;--mut:#6f6a61;--line:#e3ded3;--acc:#c2410c;--card:#fff;--soft:#f1ede3}
[data-theme=dark]{--bg:#131211;--ink:#ece7dd;--mut:#9a948a;--line:#2c2a27;--acc:#fb923c;--card:#1c1a18;--soft:#211f1c}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.7 -apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
a{color:inherit}header{display:flex;justify-content:space-between;align-items:center;padding:20px clamp(20px,6vw,72px);border-bottom:1px solid var(--line)}
.brand{font-weight:800;letter-spacing:-.02em;text-decoration:none;font-size:19px}.brand i{color:var(--acc);font-style:normal}
nav{display:flex;gap:22px;align-items:center;font-size:14px}nav a{text-decoration:none;color:var(--mut)}nav a:hover{color:var(--ink)}
#tg{background:none;border:1px solid var(--line);border-radius:99px;padding:5px 13px;color:var(--ink);cursor:pointer;font-size:13px}
main{padding:clamp(36px,7vw,84px) clamp(20px,6vw,72px);max-width:1180px;margin:auto}
.kick{color:var(--acc);font-size:13px;font-weight:700;letter-spacing:.22em;text-transform:uppercase}
h1{font-size:clamp(40px,7vw,76px);line-height:1.08;letter-spacing:-.03em;margin:14px 0 18px;max-width:12em}
.lede{color:var(--mut);font-size:18px;max-width:36em}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:16px;margin-top:48px}
.card{background:var(--card);border:1px solid var(--line);border-radius:18px;padding:26px;text-decoration:none;display:block;transition:transform .18s,border-color .18s}
a.card:hover{transform:translateY(-3px);border-color:var(--acc)}
.card .no{color:var(--acc);font-weight:800;font-size:13px}.card h2{margin:10px 0 8px;font-size:21px}.card p{color:var(--mut);margin:0;font-size:15px}
.tag{display:inline-block;background:var(--soft);border-radius:99px;padding:2px 11px;font-size:12px;color:var(--mut);margin-top:16px}
.empty{border:1.5px dashed var(--line);border-radius:18px;padding:56px 28px;text-align:center;margin-top:44px}
.empty b{font-size:22px}.empty p{color:var(--mut)}
.price{font-size:30px;font-weight:800;color:var(--acc)}
form{max-width:420px;margin-top:28px}label{display:block;margin:14px 0;font-size:14px;color:var(--mut)}
input{width:100%;padding:12px 14px;border:1px solid var(--line);border-radius:12px;background:var(--card);color:var(--ink);font-size:16px;margin-top:6px}
button.buy{background:var(--acc);color:#fff;border:0;border-radius:12px;padding:13px 34px;font-size:16px;font-weight:700;cursor:pointer}
.err{color:#dc2626}footer{padding:26px clamp(20px,6vw,72px);border-top:1px solid var(--line);color:var(--mut);font-size:13px;display:flex;justify-content:space-between;flex-wrap:wrap;gap:10px}
</style></head><body>
<header><a class="brand" href="/">zhong-er<i>.</i>com</a>
<nav><a href="/">博客</a><a href="/lab">Lab</a><a href="/shop">商城</a>
<button id="tg" onclick="var d=document.documentElement,t=d.dataset.theme==='dark'?'light':'dark';d.dataset.theme=t;try{localStorage.setItem('ze-theme',t)}catch(e){}">暗色</button></nav></header>
`
const pageFoot = `<footer><span>© zhong-er.com · 一个人做的站</span><span>served by zhonger-go {{.Version}}</span></footer>
</body></html>`

var labTmpl = template.Must(template.New("lab").Parse(pageHead + `
<main><div class="kick">Lab · AI 玩具</div>
<h1>小玩具，<br>慢慢长出来。</h1>
<p class="lede">这里放 AI 应用开发的实测小玩意儿：能跑的、好玩的、踩过坑的。做一个，上一个，不凑数。</p>
<div class="grid">
<div class="card"><span class="no">01</span><h2>图文生成样本</h2><p>AI 图文生成器跑出的真实样本，每周更新，成本和效果都摊开写。</p><span class="tag">已上线 · 博客里看</span></div>
<div class="card"><span class="no">02</span><h2>用量与账单</h2><p>token 用量、剩余百分比、云空间占用，一页看清。</p><span class="tag">自用中</span></div>
<div class="card"><span class="no">03</span><h2>下一个玩具</h2><p>还在工位上。想看什么，先去博客留言区喊一声。</p><span class="tag">筹备中</span></div>
</div></main>` + pageFoot))

var shopListTmpl = template.Must(template.New("shopList").Funcs(tmplFuncs).Parse(pageHead + `
<main><div class="kick">Shop · 商城</div>
<h1>卖点自己<br>用过的东西。</h1>
<p class="lede">只上架亲自跑通、能售后的。不囤货，不刷单，付款走加好友转账。</p>
{{if .Products}}<div class="grid">
{{range .Products}}<a class="card" href="/shop/{{.Slug}}"><h2>{{.Name}}</h2><p>{{.Description}}</p><p class="price">{{formatMoney .PriceCents .Currency}}</p></a>{{end}}
</div>{{else}}
<div class="empty"><b>货架还空着</b><p>第一件商品筹备中。上架前先去博客看看实测文章，买不买心里有数。</p>
<p><a href="/" style="color:var(--acc);font-weight:700">去博客逛逛 →</a></p></div>
{{end}}</main>` + pageFoot))

var shopDetailTmpl = template.Must(template.New("shopDetail").Funcs(tmplFuncs).Parse(pageHead + `
<main><div class="kick">Shop · 商品</div>
<h1>{{.Product.Name}}</h1>
<p class="lede">{{.Product.Description}}</p>
<p class="price">{{formatMoney .Product.PriceCents .Product.Currency}}</p>
{{if .Error}}<p class="err">{{.Error}}</p>{{end}}
<form method="post" action="/shop/{{.Product.Slug}}/buy">
<label>邮箱<input type="email" name="email" required></label>
<label>数量<input type="number" name="quantity" value="1" min="1" max="100" required></label>
<button class="buy" type="submit">下单</button></form>
<p><a href="/shop">← 返回商城</a></p></main>` + pageFoot))
