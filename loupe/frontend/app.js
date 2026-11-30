// Interface de Loupe.
(function () {
  const { el, t, txt } = E;
  let last = null; // RunResult du dernier diagnostic
  let tabs = null;
  const opts = { minutes: 0, days: 90, out: '' };

  const data = () => (last && last.result ? last.result.data : null);
  const sec = (ms) => (ms ? (ms / 1000).toFixed(1) + ' s' : '—');
  const yn = (b) => (b ? t('yes') : t('no'));
  const need = (render) => () => (data() ? render(data()) : E.panel(null, el('p', { class: 'empty' }, t('run.none'))));

  function radios(name, choices, value, onchange) {
    return el('div', { class: 'row' }, choices.map(([v, label]) => el('label', { class: 'chk' },
      el('input', { type: 'radio', name, checked: v === value, onchange: () => onchange(v) }), label)));
  }

  function runTab() {
    const prog = E.progress();
    prog.classList.add('hidden');
    const status = el('div');
    const outInput = el('input', { type: 'text', value: opts.out, style: 'flex:1', oninput: (e) => (opts.out = e.target.value) });
    const btn = E.button(t('run.start'), async () => {
      btn.disabled = true;
      prog.classList.remove('hidden');
      prog.set(0, t('gui.running'));
      E.clear(status);
      try {
        last = await E.app().Diagnose(opts.out, opts.minutes, opts.days);
        prog.set(100, t('gui.done'));
        if (last.error && !last.result) throw new Error(last.error);
        tabs.show('summary');
      } catch (e) { E.err(e); } finally { btn.disabled = false; }
    }, 'primary');
    E.on('progress', (pct) => prog.set(pct));
    if (!opts.out) E.common().DefaultOut().then((o) => { opts.out = o; outInput.value = o; });
    return el('div', null,
      E.panel(t('tab.run'),
        el('p', { class: 'muted' }, t('run.intro')),
        E.info.admin ? null : el('div', { class: 'note warn' }, t('run.admin_note')),
        el('h3', null, t('run.sampling')),
        radios('min', [[0, t('run.sampling_off')], [1, t('run.sampling_1')], [5, t('run.sampling_5')]], opts.minutes, (v) => (opts.minutes = v)),
        el('h3', null, t('run.days')),
        radios('days', [[30, t('run.days_30')], [90, t('run.days_90')]], opts.days, (v) => (opts.days = v)),
        el('h3', null, t('gui.out_dir')),
        el('div', { class: 'row' }, outInput, E.button(t('gui.browse'), async () => { const d = await E.common().ChooseDir(t('gui.out_dir')); if (d) { opts.out = d; outInput.value = d; } })),
        el('div', { class: 'row', style: 'margin-top:12px' }, btn), prog, status));
  }

  function summaryTab(d) {
    const r = last.result;
    return el('div', null,
      E.panel(t('tab.summary'),
        el('div', { class: 'verdict ' + r.status }, t('status.' + r.status)),
        el('ul', null, r.summary.map((s) => el('li', null, txt(s)))),
        E.resultBar(last.out)),
      E.panel(t('summary.conclusions'), E.findings(d.conclusions, { onLink: (f) => t('summary.purge', { action: f.link.replace('purge:', '') }) })),
      d.lacunes.length ? E.panel(t('run.gaps'), el('ul', null, d.lacunes.map((g) => el('li', null, el('span', { class: 'badge' }, t('gap.' + g.reason)), ' ', txt(g.impact))))) : null);
  }

  function chart(values, labels) {
    if (!values.length) return null;
    const w = 760, h = 180, max = Math.max(60, ...values) * 1.1;
    const step = w / values.length;
    const svg = '<svg viewBox="0 0 ' + w + ' ' + h + '" style="width:100%;max-height:200px">' +
      '<line x1="0" x2="' + w + '" y1="' + (h - 60 / max * h) + '" y2="' + (h - 60 / max * h) + '" stroke="#b3261e" stroke-dasharray="4,4"/>' +
      values.map((v, i) => '<rect x="' + (i * step + step * 0.15) + '" y="' + (h - v / max * h) + '" width="' + step * 0.7 + '" height="' + v / max * h + '" fill="#c9934f"><title>' + labels[i] + ' : ' + v.toFixed(1) + ' s</title></rect>').join('') + '</svg>';
    return el('div', { html: svg });
  }

  function bootTab(d) {
    const b = d.boot;
    const hist = b.historique.filter((r) => r.total_ms > 0);
    return el('div', null,
      E.panel(t('tab.boot'), E.kv([
        [t('boot.last'), b.dernier ? sec(b.dernier.total_ms) + ' — ' + E.date(b.dernier.date) : '—'],
        [t('boot.avg'), sec(b.moyenne_ms)],
        [t('boot.fast'), yn(b.demarrage_rapide)],
        [t('boot.uptime'), t('boot.days', { n: b.uptime_jours })]])),
      E.panel(t('boot.history'), chart(hist.map((r) => r.total_ms / 1000), hist.map((r) => E.date(r.date)))),
      E.panel(t('boot.degradations'), E.table([t('col.type'), t('col.name'), t('col.file'), t('col.lost'), t('col.times'), t('col.last')],
        b.degradations.map((g) => [g.type, g.nom, g.fichier, sec(g.degradation_ms), g.occurrences, E.date(g.derniere)]))));
  }

  function logonTab(d) {
    const s = d.session;
    return el('div', null,
      E.panel('GPO', E.kv([[t('logon.gpo_computer'), sec(s.gpo.ordinateur_ms)], [t('logon.gpo_user'), sec(s.gpo.utilisateur_ms)]]),
        el('h3', null, t('logon.cse')),
        E.table([t('col.name'), t('col.duration')], s.gpo.cse.concat(s.gpo.scripts).map((c) => [c.nom, sec(c.temps_ms)]))),
      E.panel(t('logon.services'), E.table([t('col.name'), t('col.times'), t('col.last')], s.services.map((x) => [x.nom, x.occurrences, E.date(x.derniere)]))),
      E.panel(t('logon.profile'), el('p', null, s.profil.temporaire + ' / ' + s.profil.sauvegarde + ' / ' + s.profil.fuites_registre)),
      E.panel(t('logon.startup', { n: s.demarrage.actives, total: s.demarrage.total }),
        E.table([t('col.name'), t('col.source'), t('col.enabled'), t('col.command')], s.demarrage.entrees.map((e) => [e.nom, e.source, yn(e.actif), e.commande]),
          s.demarrage.entrees.map((e) => (e.actif ? '' : 'skip')))),
      E.panel(t('logon.drives'), E.table([t('col.name'), t('col.path'), t('col.reachable')], s.lecteurs.map((x) => [x.nom, x.chemin, yn(x.joignable)]),
        s.lecteurs.map((x) => (x.joignable ? 'ok' : 'fail')))));
  }

  function bsodTab(d) {
    const b = d.bsod;
    return el('div', null,
      E.panel(t('tab.bsod'), el('p', null, t('bsod.counts', { b: b.total_30j, s: b.brutaux_30j, w: b.whea.total }))),
      E.panel(t('bsod.groups'), E.table([t('col.cause'), t('col.code'), t('col.times'), t('col.last'), t('col.vendor'), t('col.confidence')],
        b.groupes.map((g) => [g.nom, g.code + ' ' + g.code_nom, g.occurrences, E.date(g.derniere), g.editeur, g.confiance]))),
      E.panel(t('bsod.timeline'), E.table([t('col.date'), t('col.code'), t('col.name'), t('col.source')], b.plantages.map((c) => [E.date(c.date), c.code, c.code_nom, c.source]))),
      E.panel(t('bsod.dumps'), E.table([t('col.file'), t('col.date'), t('col.code'), t('col.cause'), t('col.confidence')],
        b.minidumps.map((m) => [m.fichier, E.date(m.date), m.code + ' ' + m.code_nom, m.suspect || m.erreur, m.confiance]))));
  }

  function procsTab(d) {
    const p = d.conso, m = p.memoire;
    const mo = (v) => Math.round(v) + ' Mo';
    return el('div', null,
      E.panel(t('tab.procs'), el('p', null, t('procs.memory', { used: Math.round(m.engagement_mo), limit: Math.round(m.limite_mo), pct: m.engagement_pct }))),
      E.panel(t('procs.snapshot'), E.table([t('col.process'), 'PID', t('col.private'), 'CPU (s)', 'Handles'], p.instantane.map((x) => [x.nom, x.pid, mo(x.ram_mo), x.cpu_s, x.handles]))),
      p.echantillon ? E.panel(t('procs.sampling'), E.table([t('col.process'), 'PID', t('col.cpu_avg'), t('col.cpu_peak'), 'RAM'],
        p.echantillon.top_cpu.map((x) => [x.nom, x.pid, x.cpu_moyen + ' %', x.cpu_pic + ' %', mo(x.ram_pic_mo)]))) : null,
      p.fuites.length ? E.panel(t('procs.leaks'), E.table([t('col.process'), 'PID', t('col.growth')], p.fuites.map((x) => [x.nom, x.pid, '+' + mo(x.croissance_mo)]), p.fuites.map(() => 'warn'))) : null);
  }

  function powerTab(d) {
    const p = d.energie;
    return el('div', null,
      E.panel(t('power.batteries'), E.table([t('col.name'), t('col.health'), t('col.cycles')], p.batteries.map((b) => [b.nom, b.sante_pct + ' %', b.cycles]))),
      p.srum_disponible ? E.panel(t('power.srum'), E.table([t('col.name'), t('col.energy'), 'CPU (s)'], p.srum.map((a) => [a.nom, Math.round(a.energie), a.cpu_s]))) : null,
      p.minuteurs_reveil ? E.panel(t('power.wake'), el('pre', null, p.minuteurs_reveil)) : null);
  }

  function compareTab() {
    const files = { before: '', after: '' };
    const box = el('div');
    const pick = (k, input) => E.button(t('gui.browse'), async () => {
      const f = await E.common().ChooseFile(t('compare.' + k), 'result.json', '*.json');
      if (f) { files[k] = f; input.value = f; }
    });
    const ib = el('input', { type: 'text', style: 'flex:1', oninput: (e) => (files.before = e.target.value) });
    const ia = el('input', { type: 'text', style: 'flex:1', oninput: (e) => (files.after = e.target.value) });
    return E.panel(t('tab.compare'), el('p', { class: 'muted' }, t('compare.intro')),
      el('div', { class: 'row' }, el('b', null, t('compare.before')), ib, pick('before', ib)),
      el('div', { class: 'row', style: 'margin-top:6px' }, el('b', null, t('compare.after')), ia, pick('after', ia)),
      el('div', { class: 'row', style: 'margin-top:10px' }, E.button(t('compare.run'), async () => {
        try {
          const out = await E.common().DefaultOut();
          const r = await E.app().Compare(out, files.before, files.after);
          if (!r.result) throw new Error(r.error);
          E.clear(box).append(el('div', { class: 'verdict ' + r.result.status }, t('status.' + r.result.status)),
            el('ul', null, r.result.summary.map((s) => el('li', null, txt(s)))), E.findings(r.result.findings), E.resultBar(r.out));
        } catch (e) { E.err(e); }
      }, 'primary')), box);
  }

  function build() {
    tabs = E.tabs(E.$('#nav'), E.$('#main'), [
      { id: 'run', label: () => t('tab.run'), render: runTab },
      { id: 'summary', label: () => t('tab.summary'), render: need(summaryTab) },
      { id: 'boot', label: () => t('tab.boot'), render: need(bootTab) },
      { id: 'logon', label: () => t('tab.logon'), render: need(logonTab) },
      { id: 'bsod', label: () => t('tab.bsod'), render: need(bsodTab) },
      { id: 'procs', label: () => t('tab.procs'), render: need(procsTab) },
      { id: 'power', label: () => t('tab.power'), render: need(powerTab) },
      { id: 'compare', label: () => t('tab.compare'), render: compareTab },
    ]);
  }

  E.onLang(() => { const cur = tabs.current(); build(); tabs.show(cur); });
  E.init(build).catch(E.err);
})();
