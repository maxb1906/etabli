// Interface de Purge : analyse → plan → confirmation → exécution.
(function () {
  const { el, t, txt } = E;
  let tabs = null;
  let planRun = null;   // RunResult de « plan »
  let runs = [];        // RunResult des exécutions
  const opts = { profile: 'standard', days: 90, exclude: '', allowNoRP: false };
  let selected = {};
  const sep = (p) => (p.indexOf('\\') >= 0 ? '\\' : '/');
  const riskRank = { none: 0, low: 1, medium: 2, high: 3 };

  function analyseTab() {
    const prog = E.progress(); prog.classList.add('hidden');
    const btn = E.button(t('an.run'), async () => {
      btn.disabled = true; prog.classList.remove('hidden'); prog.set(5, t('gui.running'));
      try {
        const out = await E.common().DefaultOut();
        planRun = await E.app().Plan(out, opts.profile, opts.days, opts.exclude);
        if (!planRun.result) throw new Error(planRun.error);
        selected = {};
        for (const a of planRun.result.data.plan.actions) selected[a.id] = a.selected;
        tabs.show('plan');
      } catch (e) { E.err(e); } finally { btn.disabled = false; }
    }, 'primary');
    const imp = E.button(t('an.cadastre'), async () => {
      try {
        const file = await E.common().ChooseFile(t('an.cadastre'), '', '*.json');
        if (!file) return;
        imp.disabled = true; prog.classList.remove('hidden'); prog.set(5, t('gui.running'));
        const out = await E.common().DefaultOut();
        planRun = await E.app().PlanCadastre(out, file);
        if (!planRun.result) throw new Error(planRun.error);
        selected = {};
        for (const a of planRun.result.data.plan.actions) selected[a.id] = a.selected;
        tabs.show('plan');
      } catch (e) { E.err(e); } finally { imp.disabled = false; }
    });
    E.on('progress', (pct, label) => prog.set(pct, label));
    return E.panel(t('tab.analyse'), el('p', { class: 'muted' }, t('an.intro')),
      el('h3', null, t('an.profile')),
      el('div', null, [['prudent', 'an.prudent'], ['standard', 'an.standard'], ['poste-recycle', 'an.recycle']].map(([v, k]) =>
        el('label', { class: 'chk' }, el('input', { type: 'radio', name: 'p', checked: opts.profile === v, onchange: () => (opts.profile = v) }), t(k)))),
      el('div', { class: 'kv', style: 'margin-top:10px' },
        el('div', { class: 'k' }, t('an.days')), el('input', { type: 'number', value: opts.days, oninput: (e) => (opts.days = Number(e.target.value) || 90) }),
        el('div', { class: 'k' }, t('an.exclude')), el('input', { type: 'text', value: opts.exclude, oninput: (e) => (opts.exclude = e.target.value) })),
      el('div', { class: 'row', style: 'margin-top:12px' }, btn, imp),
      el('p', { class: 'muted' }, t('an.cadastre_hint')), prog);
  }

  function totals(actions) {
    let n = 0, size = 0, risk = 'none', irr = 0, admin = false;
    for (const a of actions) if (selected[a.id]) {
      n++; size += a.size; if (riskRank[a.risk] > riskRank[risk]) risk = a.risk; if (!a.reversible) irr++; if (a.admin) admin = true;
    }
    return { n, size, risk, irr, admin };
  }

  function planTab() {
    if (!planRun || !planRun.result) return E.panel(null, el('p', { class: 'empty' }, t('plan.none')));
    const plan = planRun.result.data.plan;
    const tot = el('div', { class: 'note' });
    const refresh = () => {
      const x = totals(plan.actions);
      tot.textContent = t('plan.totals', { n: x.n, size: E.size(x.size), risk: t('risk.' + x.risk), irr: x.irr }) +
        (riskRank[x.risk] >= 2 ? ' — ' + t('plan.rp') : '') + (x.admin && !E.info.admin ? ' — ' + t('plan.uac') : '');
      tot.className = 'note ' + (riskRank[x.risk] >= 3 ? 'fail' : riskRank[x.risk] >= 2 ? 'warn' : '');
    };
    const groups = {};
    for (const a of plan.actions) (groups[a.category] = groups[a.category] || []).push(a);
    const panels = Object.keys(groups).map((cat) => E.panel(t('cat.' + cat), groups[cat].map((a) => el('div', { class: 'finding sev-' + ({ low: 'low', medium: 'medium', high: 'high' }[a.risk] || 'info') },
      el('label', { class: 'chk' }, el('input', { type: 'checkbox', checked: !!selected[a.id], onchange: (e) => { selected[a.id] = e.target.checked; refresh(); } }),
        el('span', { class: 'title' }, txt(a.title))),
      el('div', { class: 'hint' },
        [t('risk.' + a.risk), a.size ? E.size(a.size) : null, a.reversible ? t('plan.reversible') : t('plan.irreversible'), a.reboot ? t('plan.reboot') : null, a.admin ? t('plan.admin') : null].filter((x) => x).join(' · ')),
      el('details', null, el('summary', null, t('gui.details')), el('ul', { class: 'small' },
        a.steps.map((s) => el('li', null, s.kind + ' ' + s.target + (txt(s.detail) ? ' — ' + txt(s.detail) : ''))),
        (a.warnings || []).map((w) => el('li', { style: 'color:var(--warn)' }, '⚠ ' + txt(w)))))))));
    refresh();
    const exec = async () => {
      try {
        const ids = Object.keys(selected).filter((k) => selected[k]);
        runs = await E.app().Apply(planRun.out + sep(planRun.out) + 'plan.json', ids, opts.allowNoRP);
        tabs.show('result');
      } catch (e) { E.err(e); }
    };
    return el('div', null,
      E.panel(t('tab.plan'), tot, E.resultBar(planRun.out),
        planRun.result.gaps.length ? el('ul', { class: 'small muted' }, planRun.result.gaps.map((g) => el('li', null, txt(g.impact)))) : null),
      panels,
      E.panel(null,
        el('label', { class: 'chk' }, el('input', { type: 'checkbox', checked: opts.allowNoRP, onchange: (e) => (opts.allowNoRP = e.target.checked) }), t('plan.allow_no_rp')),
        E.confirmBox(t('plan.confirm'), t('plan.execute'), exec)));
  }

  function resultTab() {
    if (!runs.length) return E.panel(null, el('p', { class: 'empty' }, t('res.none')));
    return el('div', null, runs.map((r) => {
      if (!r.result) return E.panel(t('gui.error'), el('div', { class: 'note fail' }, r.error || ('code ' + r.code)));
      const rep = r.result.data.execution;
      return E.panel(r.out,
        el('div', { class: 'verdict ' + r.result.status }, t('status.' + r.result.status) + (r.result.reboot_required ? ' — ' + t('report.reboot') : '')),
        el('ul', null, r.result.summary.map((s) => el('li', null, txt(s)))),
        rep ? E.table([t('col.status'), t('col.action'), t('col.size')], rep.actions.map((x) => [x.statut, txt(x.title) + (x.erreur ? ' — ' + x.erreur : ''), E.size(x.libere)]),
          rep.actions.map((x) => ({ done: 'ok', failed: 'fail', skipped: 'warn' }[x.statut]))) : E.findings(r.result.findings),
        E.resultBar(r.out));
    }));
  }

  function historyTab() {
    const box = el('div');
    E.app().History().then((items) => {
      if (!items || !items.length) { box.append(E.panel(null, el('p', { class: 'empty' }, t('hist.empty')))); return; }
      box.append(E.panel(t('tab.history'), E.table([t('col.date'), t('col.action'), t('col.target'), t('col.status'), ''], items.map((it) => [
        E.date(it.time), it.action, it.target, it.status + (it.error ? ' : ' + it.error : ''),
        it.undone ? t('hist.undone') : it.reversible ? E.button(t('hist.undo'), async () => {
          if (!confirm(t('hist.confirm', { id: it.id }))) return;
          const r = await E.app().Undo(it.id);
          if (r.result && r.code === 0) E.toast(txt(r.result.summary[0])); else E.err(r.error || ('code ' + r.code));
          tabs.show('history');
        }) : t('hist.irreversible')]))));
    }).catch(E.err);
    return box;
  }

  function trashTab() {
    const box = el('div');
    E.app().Trash().then((items) => {
      if (!items || !items.length) { box.append(E.panel(null, el('p', { class: 'empty' }, t('trash.empty')))); return; }
      const act = (op, it) => async () => {
        if (op === 'delete' && !confirm(t('trash.confirm_delete', { label: it.label }))) return;
        const r = await E.app().TrashAction(op, it.id);
        if (r.code !== 0) E.err(r.error || ('code ' + r.code));
        tabs.show('trash');
      };
      box.append(E.panel(t('tab.trash'), E.table([t('col.date'), t('col.action'), t('col.origin'), t('col.size'), ''], items.map((it) => [
        E.date(it.moved) + ' — ' + t('trash.expires', { d: E.date(it.expires) }), it.label, it.original, E.size(it.size),
        el('div', { class: 'row' }, E.button(t('trash.restore'), act('restore', it)), E.button(t('trash.delete'), act('delete', it), 'danger'))]))));
    }).catch(E.err);
    return box;
  }

  function build() {
    tabs = E.tabs(E.$('#nav'), E.$('#main'), [
      { id: 'analyse', label: () => t('tab.analyse'), render: analyseTab },
      { id: 'plan', label: () => t('tab.plan'), render: planTab },
      { id: 'result', label: () => t('tab.result'), render: resultTab },
      { id: 'history', label: () => t('tab.history'), render: historyTab },
      { id: 'trash', label: () => t('tab.trash'), render: trashTab },
    ]);
  }
  E.onLang(() => { const cur = tabs.current(); build(); tabs.show(cur); });
  E.init(build).catch(E.err);
})();
