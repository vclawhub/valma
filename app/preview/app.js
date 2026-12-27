(function () {
  'use strict';

  var STEP_LABELS = ['Welcome', 'Your Mac', 'Helper', 'Your key', 'Ready'];
  var PRIMARY_LABELS = ['Get started', 'Continue', 'Continue', 'Continue', 'Open Alma and start chatting'];

  var state = {
    screen: 'splash',
    completed: false,
    step: 1,
    s2Found: false,
    s3Done: [false, false, false],
    s4State: 'waiting' // waiting | connecting | connected
  };

  var stepTimers = [];
  var splashTimer = null;

  function $(id) { return document.getElementById(id); }

  var screens = {
    splash: $('splash'),
    landing: $('landing'),
    wizard: $('wizard')
  };
  var win = $('window');
  var themeToggle = $('themeToggle');

  function clearStepTimers() {
    stepTimers.forEach(clearTimeout);
    stepTimers = [];
  }

  function clearSplashTimer() {
    if (splashTimer !== null) {
      clearTimeout(splashTimer);
      splashTimer = null;
    }
  }

  function showScreen(name) {
    state.screen = name;
    Object.keys(screens).forEach(function (key) {
      screens[key].classList.toggle('active', key === name);
    });
    if (name !== 'wizard') clearStepTimers();
    if (name !== 'splash') clearSplashTimer();
  }

  /* ---------- S0 · Splash ---------- */

  function restartAnimation(el) {
    el.style.animation = 'none';
    void el.offsetWidth;
    el.style.animation = '';
  }

  function startSplash() {
    showScreen('splash');
    restartAnimation($('splashFill'));
    restartAnimation(document.querySelector('.splash-inner'));
    clearSplashTimer();
    splashTimer = setTimeout(function () {
      splashTimer = null;
      goLanding();
    }, 2000);
  }

  function skipSplash() {
    clearSplashTimer();
    goLanding();
  }

  /* ---------- S1 · Landing ---------- */

  function renderLanding() {
    var pill = $('statusPill');
    pill.textContent = state.completed ? '● Setup complete' : 'Ready to set up';
    pill.classList.toggle('success', state.completed);

    $('landingPrimary').textContent = state.completed ? 'Open Alma →' : 'Start setup →';

    var sec = $('landingSecondary');
    sec.textContent = state.completed ? 'Set up again' : 'What gets installed? ▾';

    if (state.completed) {
      $('inventory').hidden = true;
      sec.setAttribute('aria-expanded', 'false');
    }
  }

  function goLanding() {
    clearSplashTimer();
    renderLanding();
    showScreen('landing');
  }

  function onLandingPrimary() {
    if (state.completed) {
      // "Open Alma →" — no external app in this preview; intentionally inert.
      return;
    }
    startWizard(1);
  }

  function onLandingSecondary() {
    if (state.completed) {
      startWizard(1);
      return;
    }
    var inv = $('inventory');
    var nextHidden = !inv.hidden;
    inv.hidden = nextHidden;
    $('landingSecondary').setAttribute('aria-expanded', String(!nextHidden));
  }

  /* ---------- S2 · Wizard ---------- */

  function startWizard(step) {
    clearStepTimers();
    showScreen('wizard');
    enterStep(step);
  }

  function enterStep(n) {
    clearStepTimers();
    state.step = n;

    if (n === 2) state.s2Found = false;
    if (n === 3) state.s3Done = [false, false, false];
    if (n === 4) state.s4State = 'waiting';
    if (n === 5) state.completed = true;

    renderStepper();
    $('wizardCount').textContent = n + ' of 5';
    $('backBtn').disabled = n === 1;
    $('nextBtn').textContent = PRIMARY_LABELS[n - 1];

    renderStepBody(n);

    if (n === 2) {
      stepTimers.push(setTimeout(function () {
        if (state.screen === 'wizard' && state.step === 2) {
          state.s2Found = true;
          renderStepBody(2);
        }
      }, 700));
    }

    if (n === 3) {
      [500, 1000, 1500].forEach(function (delay, i) {
        stepTimers.push(setTimeout(function () {
          if (state.screen === 'wizard' && state.step === 3) {
            state.s3Done[i] = true;
            updateStep3();
          }
        }, delay));
      });
    }
  }

  function renderStepper() {
    var n = state.step;
    $('stepper').innerHTML = STEP_LABELS.map(function (label, i) {
      var idx = i + 1;
      var cls = idx < n ? 'done' : idx === n ? 'active' : 'upcoming';
      var inner = cls === 'done' ? '✓' : String(idx);
      return '<div class="step ' + cls + '">' +
        '<div class="step-circle">' + inner + '</div>' +
        '<div class="step-label">' + label + '</div>' +
        '</div>';
    }).join('');
  }

  function step1Html() {
    return '' +
      '<h2 class="step-h2">Welcome to Valma</h2>' +
      '<p class="lead">We\'ll set up your chat app and helper in about 2 minutes. You only need to do one thing: paste your AI key.</p>' +
      '<div class="bullet-list">' +
        '<div class="bullet-row"><span class="bullet-num">1</span><div>' +
          '<div class="bullet-title">Your chat window</div>' +
          '<div class="bullet-sub">Alma opens in one click — the app you\'ll talk to every day.</div>' +
        '</div></div>' +
        '<div class="bullet-row"><span class="bullet-num">2</span><div>' +
          '<div class="bullet-title">A tiny helper</div>' +
          '<div class="bullet-sub">Runs quietly and connects Alma to the AI you choose. It starts by itself when you turn on your Mac.</div>' +
        '</div></div>' +
        '<div class="bullet-row"><span class="bullet-num">3</span><div>' +
          '<div class="bullet-title">Your key, once</div>' +
          '<div class="bullet-sub">Paste it into the helper\'s window a single time. Your key never enters a chat, a prompt, or a log.</div>' +
        '</div></div>' +
      '</div>';
  }

  function step2Html() {
    var status = state.s2Found
      ? '<span class="check-circle">✓</span><span class="status-text found">Alma found — version 0.4.3142 ✓</span>'
      : '<span class="spinner"></span><span class="status-text">Checking…</span>';
    return '' +
      '<h2 class="step-h2">Checking your Mac</h2>' +
      '<div class="status-card">' + status + '</div>' +
      '<p class="detail">We checked /Applications and your running apps.</p>';
  }

  var STEP3_LINES = [
    'Downloading helper (63 MB)',
    'Starting it so it runs when your Mac turns on',
    'Checking the connection'
  ];

  function step3LinesHtml() {
    var activeAssigned = false;
    return STEP3_LINES.map(function (text, i) {
      var done = state.s3Done[i];
      var icon;
      if (done) {
        icon = '<span class="check-circle">✓</span>';
      } else if (!activeAssigned) {
        activeAssigned = true;
        icon = '<span class="spinner"></span>';
      } else {
        icon = '<span class="pending-dot"></span>';
      }
      return '<div class="status-line' + (done ? ' done' : '') + '">' +
        '<span class="line-icon">' + icon + '</span>' +
        '<span>' + text + '</span>' +
        '</div>';
    }).join('');
  }

  function step3Html() {
    return '' +
      '<h2 class="step-h2">Setting up your tiny helper</h2>' +
      '<div class="status-lines" id="s3Lines">' + step3LinesHtml() + '</div>' +
      '<p class="detail">It lives in your menu bar. You can quit this window and the helper keeps working.</p>';
  }

  function updateStep3() {
    var host = $('s3Lines');
    if (host) host.innerHTML = step3LinesHtml();
  }

  function step4Html() {
    var connected = state.s4State === 'connected';
    var statusCls = 'key-status' + (connected ? ' connected' : ' pulsing');
    var statusText = connected ? '✓ Model connected' : 'Waiting for your model…';
    var btnText = connected ? '✓ Model connected' : 'Open the helper window';
    var btnDisabled = state.s4State !== 'waiting' ? ' disabled' : '';

    return '' +
      '<h2 class="step-h2">Your key — one time only</h2>' +
      '<div class="step4-grid">' +
        '<ol class="ol-steps">' +
          '<li>Click <strong>“Open the helper window”</strong>.</li>' +
          '<li>In the window: Providers → ＋ Add provider → pick your vendor → paste your key → Save.</li>' +
        '</ol>' +
        '<div class="helper-mock" aria-hidden="true">' +
          '<div class="helper-titlebar"><span class="h-dots"><i></i><i></i><i></i></span>Magpie</div>' +
          '<div class="helper-tabs">' +
            '<span class="h-tab active">Providers</span>' +
            '<span class="h-tab">Models</span>' +
            '<span class="h-tab">Settings</span>' +
          '</div>' +
          '<div class="helper-body">' +
            '<div class="h-label">Model</div>' +
            '<div class="h-input">zhipu/glm-5.3-flash</div>' +
            '<div class="h-label">API key</div>' +
            '<div class="h-input masked">••••••••••••••••••••</div>' +
          '</div>' +
        '</div>' +
      '</div>' +
      '<div class="key-status-row">' +
        '<span class="' + statusCls + '">' + statusText + '</span>' +
        '<button id="openHelperBtn" class="btn outline" type="button"' + btnDisabled + '>' + btnText + '</button>' +
      '</div>';
  }

  function step5Html() {
    return '' +
      '<div class="step5">' +
        '<div class="big-check">✓</div>' +
        '<h2 class="step-h2 big">You\'re ready.</h2>' +
        '<p class="lead">One test message was answered — Alma, the helper, and your model all talk to each other.</p>' +
        '<div class="info-cards">' +
          '<div class="info-card">' +
            '<div class="info-title">Add another AI model later</div>' +
            '<div class="info-body">Open the helper window any time to add providers or switch models.</div>' +
          '</div>' +
          '<div class="info-card">' +
            '<div class="info-title">For your helper: send valma-setup-log.txt</div>' +
            '<div class="info-body">If anything looks off, that log helps us see exactly what happened.</div>' +
          '</div>' +
        '</div>' +
        '<button id="replayWizardBtn" class="btn ghost" type="button">Replay the wizard</button>' +
      '</div>';
  }

  function renderStepBody(n) {
    var host = $('stepBody');
    var html;
    if (n === 1) html = step1Html();
    else if (n === 2) html = step2Html();
    else if (n === 3) html = step3Html();
    else if (n === 4) html = step4Html();
    else html = step5Html();
    host.innerHTML = html;

    if (n === 4) {
      var openBtn = $('openHelperBtn');
      if (openBtn) openBtn.addEventListener('click', onOpenHelper);
    }
    if (n === 5) {
      var replay = $('replayWizardBtn');
      if (replay) replay.addEventListener('click', function () { startWizard(1); });
    }
  }

  function onOpenHelper() {
    if (state.s4State !== 'waiting') return;
    state.s4State = 'connecting';
    renderStepBody(4);
    stepTimers.push(setTimeout(function () {
      if (state.screen === 'wizard' && state.step === 4) {
        state.s4State = 'connected';
        renderStepBody(4);
      }
    }, 1200));
  }

  function onNext() {
    if (state.step < 5) {
      enterStep(state.step + 1);
      return;
    }
    state.completed = true;
    goLanding();
  }

  function onBack() {
    if (state.step > 1) enterStep(state.step - 1);
  }

  function goHome() {
    goLanding();
  }

  /* ---------- Keyboard ---------- */

  document.addEventListener('keydown', function (e) {
    var key = e.key;
    var target = e.target || {};
    var tag = target.tagName || '';
    var interactive = tag === 'BUTTON' || tag === 'INPUT' || tag === 'TEXTAREA' ||
      tag === 'SELECT' || tag === 'A' || target.isContentEditable === true;

    if (state.screen === 'splash') {
      if (key === ' ' || key === 'Enter' || key === 'Escape') {
        e.preventDefault();
        skipSplash();
      }
      return;
    }

    if (state.screen === 'wizard') {
      if (key === 'Escape') {
        e.preventDefault();
        goHome();
        return;
      }
      if ((key === ' ' || key === 'Enter') && !interactive) {
        e.preventDefault();
        onNext();
      }
    }
  });

  /* ---------- Scaling the window to the viewport ---------- */

  function fit() {
    var vw = window.innerWidth;
    var vh = window.innerHeight;
    var scale = Math.min(1, (vw - 32) / 1120, (vh - 32) / 760);
    win.style.transform = 'scale(' + scale + ')';
  }

  /* ---------- Theme (prefers-color-scheme + preview-only toggle) ---------- */

  var mq = window.matchMedia('(prefers-color-scheme: dark)');
  var userPickedTheme = false;

  function applyTheme(theme) {
    document.documentElement.setAttribute('data-theme', theme);
    themeToggle.textContent = 'Preview: ' + theme;
  }

  themeToggle.addEventListener('click', function () {
    userPickedTheme = true;
    var current = document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
    applyTheme(current === 'dark' ? 'light' : 'dark');
  });

  function onSystemThemeChange() {
    if (!userPickedTheme) applyTheme(mq.matches ? 'dark' : 'light');
  }
  if (mq.addEventListener) mq.addEventListener('change', onSystemThemeChange);
  else if (mq.addListener) mq.addListener(onSystemThemeChange);

  /* ---------- Wiring ---------- */

  $('splash').addEventListener('click', function () {
    if (state.screen === 'splash') skipSplash();
  });
  $('splash').addEventListener('pointerdown', function () {
    if (state.screen === 'splash') skipSplash();
  });

  $('replayBtn').addEventListener('click', function () { startWizard(1); });
  $('landingPrimary').addEventListener('click', onLandingPrimary);
  $('landingSecondary').addEventListener('click', onLandingSecondary);
  $('homeBtn').addEventListener('click', goHome);
  $('backBtn').addEventListener('click', onBack);
  $('nextBtn').addEventListener('click', onNext);

  window.addEventListener('resize', fit);

  /* ---------- Boot ---------- */

  applyTheme(mq.matches ? 'dark' : 'light');
  fit();
  renderLanding();
  startSplash();
})();
