var get={Path:function(n){var p=location.pathname.split("/").filter(Boolean);return n>=1&&n<=p.length?p[n-1]:""},Status:function(){return String(typeof __pierrotStatus>"u"?200:__pierrotStatus)}},client={Redirect:function(url){var t=setTimeout(function(){location.assign(url)},0);return{newTab:function(){clearTimeout(t),window.open(url,"_blank","noopener")}}}},time={Sleep:function(n){var wait=function(ms){return new Promise(function(done){setTimeout(function(){done(),typeof __pierrotUpdate=="function"&&Promise.resolve().then(__pierrotUpdate)},n*ms)})};return{msec:function(){return wait(1)},sec:function(){return wait(1e3)},min:function(){return wait(60*1e3)},hr:function(){return wait(3600*1e3)},day:function(){return wait(1440*60*1e3)},week:function(){return wait(10080*60*1e3)},month:function(){return wait(720*60*60*1e3)},year:function(){return wait(365*24*60*60*1e3)}}}};document.documentElement.setAttribute("data-theme","light");let status=get.Status(),count=30;async function timeToHome(){for(;count>0;)await time.Sleep(1).sec(),count--;client.Redirect("/")}async function redirectToHome(){client.Redirect("/")}timeToHome();function __pierrotEsc(v){return String(v).replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;").replace(/"/g,"&quot;")}var __pierrotBlocks=[function(){var __h="";return status==404&&(__h+=`    <p class="error-code">- error / 404</p>

    <h1>404</h1>
    <h2>This route does not compile</h2>
    <p class="error-message">
        The page you are looking for does not exist, or has not been written yet.
        Heading back home in <span class="count">`+__pierrotEsc(typeof count>"u"?"":count)+`s</span>
    </p>

    <button onclick="redirectToHome(); __pierrotUpdate()">back to home -></button>
`),__h}];function __pierrotUpdate(){__pierrotBlocks.forEach(function(fn,i){document.querySelectorAll('[data-pierrot-block="'+i+'"]').forEach(function(el){try{el.innerHTML=fn()}catch(e){console.error("pierrot: bloco "+i+":",e)}})})}__pierrotUpdate();
