/* Valma first-run prototype — all simulated, nothing installs. */
"use strict";

var FAIL_STEP = null;
try {
  var m = new URLSearchParams(location.search).get("fail");
  if (m && ["2", "3", "4", "5"].includes(m)) FAIL_STEP = parseInt(m, 10);
} catch (e) {}
var FAST = /(^|[?&])fast=1(&|$)/.test(location.search) ||
  (location.search.indexOf("fast=1") !== -1);

function delay(ms) { return FAST ? 300 : ms; }

var stepNames = ["Welcome", "Your Mac", "Connect", "Your key", "", "", "Ready"];
var screen = document.getElementById("screen");
var backlink = document.getElementById("backlink");
var current = 0;
var timers = [];

function later(fn, ms) { timers.push(setTimeout(fn, delay(ms))); }
function clearTimers() { timers.forEach(clearTimeout); timers = []; }

function setStepper(n) {
  document.querySelectorAll("#stepper span").forEach(function (el) {
    var target = parseInt(el.getAttribute("data-step"), 10);
    el.classList.toggle("current", target === n);
    el.classList.toggle("done", target < n && n >= target);
  });
}

function showBack(visible, target) {
  backlink.hidden = !visible;
  backlink.onclick = visible ? function (e) { e.preventDefault(); go(target); } : null;
}

function esc(s) {
  var d = document.createElement("div");
  d.textContent = s;
  return d.innerHTML;
}

var toastTimer = null;
function toast(msg) {
  var t = document.getElementById("toast");
  t.textContent = msg;
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(function () { t.hidden = true; }, 3000);
}

function primaryBtn(label, onclick, disabled) {
  var b = document.createElement("button");
  b.textContent = label;
  b.disabled = !!disabled;
  b.onclick = onclick;
  return b;
}

function failCard(reason, retry) {
  var card = document.createElement("div");
  card.className = "card red";
  card.innerHTML =
    '<h2>Hmm, that step didn\u2019t finish.</h2>' +
    '<p class="reason">' + esc(reason) + "</p>";
  var row = document.createElement("div");
  row.className = "btnrow";
  var retryBtn = primaryBtn("Try again", retry);
  var copyBtn = primaryBtn("Copy report for my helper", function () {
    var report =
      "Valma first-run report (prototype)\n" +
      "Step: " + stepNames[current] + " (S" + current + ")\n" +
      "Result: failed (simulated)\n" +
      "Reason: " + reason + "\n" +
      "Alma: 0.4.3137 (already present)\n" +
      "Helper: magpied (starts at login)\n" +
      "Model: zhipu/glm-5.3-flash\n" +
      "Note: PROTOTYPE \u2014 everything simulated, nothing installs.";
    (navigator.clipboard && navigator.clipboard.writeText
      ? navigator.clipboard.writeText(report)
      : Promise.reject()
    ).then(
      function () { toast("Report copied to your clipboard (simulated)."); },
      function () { toast("Copy not available here \u2014 this is the prototype."); }
    );
  }, false);
  copyBtn.classList.add("secondary");
  row.appendChild(retryBtn);
  row.appendChild(copyBtn);
  card.appendChild(row);
  return card;
}

function go(n) {
  clearTimers();
  current = n;
  setStepper(n);
  render();
}

function render() {
  screen.innerHTML = "";
  var R = [renderS0, renderS1, renderS2, renderS3, renderS4, renderS5, renderS6];
  showBack(current >= 1 && current <= 5, current - 1);
  R[current]();
}

/* S0 — Welcome */
function renderS0() {
  screen.innerHTML =
    '<h1>Welcome to Valma</h1>' +
    '<p class="promise">Your own chat app \u2014 private, on this Mac, talking to any AI model you choose.</p>' +
    '<div class="pics">' +
    '<div class="pic"><span class="num">1</span><div class="cap">Your chat app</div><div class="sub">Alma, where you talk</div></div>' +
    '<div class="pic"><span class="num">2</span><div class="cap">A tiny helper</div><div class="sub">magpied, runs quietly</div></div>' +
    '<div class="pic"><span class="num">3</span><div class="cap">Your key, once</div><div class="sub">from your AI vendor</div></div>' +
    "</div>";
  screen.appendChild(primaryBtn("Get started", function () { go(1); }));
  var d = document.createElement("details");
  d.innerHTML =
    "<summary>What gets installed?</summary><ul>" +
    "<li><strong>Alma</strong> (chat app, from its maker)</li>" +
    "<li><strong>magpied</strong> (a tiny local helper, starts at login, talks only inside this Mac)</li>" +
    "<li>A pinned AI model connection</li>" +
    "</ul>";
  screen.appendChild(d);
}

/* S1 — Checking your Mac */
function renderS1() {
  screen.innerHTML =
    "<h2>Checking your Mac</h2>" +
    '<div class="pulse"></div>' +
    '<p class="center statusline">Looking for Alma\u2026</p>' +
    '<p class="demo-note">demo \u2014 simulated check</p>';
  {
    later(function () {
      screen.innerHTML =
        '<h2>Checking your Mac</h2>' +
        '<div class="card green">Alma found \u2014 version 0.4.3137 <span class="tick">\u2713</span></div>' +
        '<p class="demo-note">demo \u2014 simulated check</p>';
      var row = document.createElement("div");
      row.className = "btnrow";
      row.appendChild(primaryBtn("Continue", function () { go(2); }));
      screen.appendChild(row);
    }, 2500);
  }
}

/* S2 — Setting up your model helper */
function renderS2() {
  screen.innerHTML =
    "<h2>Setting up your model helper</h2>" +
    '<div class="progressbar"><div id="bar"></div></div>' +
    '<p class="statusline" id="s2status">Waking the helper\u2026</p>' +
    '<p class="demo-note">demo \u2014 simulated install</p>';
  var bar = document.getElementById("bar");
  var status = document.getElementById("s2status");
  var lines = ["Waking the helper\u2026", "Teaching it your model\u2026", "Almost there\u2026"];
  var DURATION = FAST ? 300 : 4000;
  var start = Date.now();
  var iv = setInterval(function () {
    var p = Math.min(100, ((Date.now() - start) / DURATION) * 100);
    bar.style.width = p + "%";
    status.textContent = lines[Math.min(2, Math.floor((p / 100) * 3))];
    if (p >= 100) {
      clearInterval(iv);
      finish();
    }
  }, 100);
  timers.push(iv);

  function finish() {
    if (FAIL_STEP === 2) {
      showFail("The helper didn\u2019t finish installing.", renderS2);
    } else {
      screen.innerHTML =
        "<h2>Setting up your model helper</h2>" +
        '<div class="card green">Helper installed \u2014 it starts automatically when you turn on your Mac.</div>';
      var row = document.createElement("div");
      row.className = "btnrow";
      row.appendChild(primaryBtn("Continue", function () { go(3); }));
      screen.appendChild(row);
    }
  }
}

/* S3 — Your key */
function renderS3() {
  screen.innerHTML =
    "<h2>Your key \u2014 one time only</h2>" +
    '<div class="keygrid">' +
    '<div><ol class="bigsteps">' +
    "<li>Click <strong>\u201cOpen the Magpie window\u201d</strong> below.</li>" +
    "<li>In the window: <strong>Providers</strong> \u2192 <strong>\uFF0B Add provider</strong> \u2192 pick your AI vendor \u2192 paste your key \u2192 <strong>Save</strong>.</li>" +
    "</ol></div>" +
    '<div class="magpie" aria-hidden="true">' +
    '<div class="titlebar">Magpie</div>' +
    '<div class="body">' +
    '<div class="sidebar"><div class="active">Providers</div><div>Models</div><div>Settings</div></div>' +
    '<div class="panel"><h4>Providers</h4>' +
    '<div class="addbtn">\uFF0B Add provider</div>' +
    '<div class="prov-item">zhipu/glm-5.3-flash</div>' +
    '<div class="keyfield">\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022</div>' +
    "</div></div></div></div>" +
    '<div class="livestatus" id="livestatus"><span class="dot pulsing-dot"></span><span id="livetext">Waiting for your model to appear\u2026</span></div>';
  screen.appendChild(primaryBtn("Open the Magpie window", function () {
    toast("In the real installer this opens the Magpie window");
  }));

  var row = document.createElement("div");
  row.className = "btnrow";
  var cont = primaryBtn("Continue", function () { go(4); }, true);
  cont.id = "s3continue";
  row.appendChild(cont);
  screen.appendChild(row);

  later(function () {
    if (FAIL_STEP === 3) {
      var ls = document.getElementById("livestatus");
      if (ls) showFail("We didn\u2019t see your model appear. Check the key was saved.", renderS3);
    } else {
      var ls2 = document.getElementById("livestatus");
      if (!ls2) return;
      ls2.classList.add("ok");
      var dot = ls2.querySelector(".dot");
      dot.classList.remove("pulsing-dot");
      document.getElementById("livetext").textContent = "\u2713 Model connected";
      document.getElementById("s3continue").disabled = false;
    }
  }, 6000);
}

/* S4 — Connecting Alma */
function renderS4() {
  screen.innerHTML =
    "<h2>Connecting Alma to your model</h2>" +
    '<div class="pulse"></div>' +
    '<p class="center statusline">Introducing Alma to your model\u2026</p>';
  later(function () {
    if (FAIL_STEP === 4) {
      showFail("Alma couldn\u2019t reach the model.", renderS4);
    } else {
      screen.innerHTML =
        "<h2>Connecting Alma to your model</h2>" +
        '<div class="card green">Connected <span class="tick">\u2713</span></div>';
      var row = document.createElement("div");
      row.className = "btnrow";
      row.appendChild(primaryBtn("Continue", function () { go(5); }));
      screen.appendChild(row);
    }
  }, 2000);
}

/* S5 — Testing your chat */
function renderS5() {
  screen.innerHTML =
    "<h2>Testing your chat</h2>" +
    '<p class="muted">We send one tiny message to make sure everything talks.</p>' +
    '<div class="chat">' +
    '<div class="bubble user">Say ALMA_MAGPIE_OK</div>' +
    '<div class="bubble bot caret" id="reply"></div>' +
    "</div>";
  var reply = document.getElementById("reply");
  var text = "ALMA_MAGPIE_OK \u2713";
  var i = 0;
  var TYPE = FAST ? 300 : 2000;
  var iv = setInterval(function () {
    i++;
    reply.textContent = text.slice(0, i);
    if (i >= text.length) {
      clearInterval(iv);
      reply.classList.remove("caret");
      done();
    }
  }, TYPE / text.length);
  timers.push(iv);

  function done() {
    if (FAIL_STEP === 5) {
      showFail("The test message didn\u2019t come back correctly.", renderS5);
    } else {
      var row = document.createElement("div");
      row.className = "btnrow";
      row.appendChild(primaryBtn("Continue", function () { go(6); }));
      screen.appendChild(row);
    }
  }
}

function showFail(reason, retry) {
  clearTimers();
  screen.innerHTML = "";
  screen.appendChild(failCard(reason, retry));
}

/* S6 — Ready */
function renderS6() {
  showBack(false);
  screen.innerHTML =
    '<div class="bigcheck">\u2705</div>' +
    '<h1 class="center">You\u2019re ready.</h1>' +
    '<div class="center" id="s6btnrow"></div>' +
    '<div class="card"><h3>Add another AI model later</h3>' +
    '<p class="muted">Open Magpie \u2192 Providers, then the same 3 moves: \uFF0B Add provider \u2192 pick your vendor \u2192 paste your key \u2192 Save.</p></div>' +
    '<div class="card"><h3>For your helper</h3>' +
    '<p class="muted">Everything that happened is in <strong>valma-setup-log.txt</strong> \u2014 send that file if anything looks odd.</p></div>' +
    '<p class="inventory">Installed just now: Alma 0.4.3137 (already present) \u00B7 magpied helper (starts at login) \u00B7 model connection zhipu/glm-5.3-flash. Nothing else changed on your Mac.</p>';
  var s6btn = primaryBtn("Open Alma and start chatting", function () {
    toast("In the real installer this opens Alma");
  });
  s6btn.className = "btn btn-primary";
  document.getElementById("s6btnrow").appendChild(s6btn);
}

go(0);
