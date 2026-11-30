// Interface de Baluchon : capture (ancien poste) et restauration (nouveau poste).
(function () {
  const { el, t, txt } = E;
  let tabs = null;
  let users = [];
  let detect = null;
  let last = null;
  const cap = { user: '', items: {}, folders: '', dest: '', pass: '', pass2: '', teamKey: '', splitGo: 0, includeOneDrive: false };
  const res = { archive: '', summary: null, pass: '', user: '', conflict: 'rename', closeApps: true, plan: null };

  function userSelect(obj) {
    return el('select', { onchange: (e) => (obj.user = e.target.value) },
      users.map((u, i) => el('option', { value: i === 0 ? '' : u.sid, selected: (i === 0 && !obj.user) || obj.user === u.sid }, u.nom + (u.courant ? ' (session)' : ''))));
  }

  function opTable(ops) {
    const shown = ops.filter((o) => o.statut !== 'manuel');
    return E.table([t('col.status'), t('col.category'), t('col.target'), t('col.detail')],
      shown.map((o) => [t('st.' + o.statut), o.element, o.cible || '', (o.conflit ? '⚠ ' : '') + txt(o.detail) + (o.erreur ? ' — ' + o.erreur : '')]),
      shown.map((o) => ({ fait: 'ok', prevu: o.conflit ? 'warn' : 'info', ignore: 'skip', echec: 'fail' }[o.statut])));
  }

  function captureTab() {
    const list = el('div');
    const est = el('div', { class: 'note' });
    const prog = E.progress(); prog.classList.add('hidden');
    const refresh = () => {
      if (!detect) return;
      let n = 0, size = 0;
      for (const d of detect.detections) if (cap.items[d.id]) { n += d.elements; size += d.taille; }
      est.textContent = t('cap.estimate', { n, size: E.size(size) });
    };
    const draw = () => {
      E.clear(list);
      if (!detect) return;
      list.append(E.panel(t('cap.categories'), detect.detections.map((d) => el('div', { class: 'finding sev-' + (d.disponible ? 'low' : 'info') },
        el('label', { class: 'chk' }, el('input', { type: 'checkbox', checked: !!cap.items[d.id], disabled: !d.disponible, onchange: (e) => { cap.items[d.id] = e.target.checked; refresh(); } }),
          el('span', { class: 'title' }, txt(d.titre)), el('span', { class: 'muted small' }, ' — ' + d.elements + ' · ' + E.size(d.taille))),
        (d.details || []).length ? el('div', { class: 'hint small' }, d.details.slice(0, 6).join(' ; ')) : null,
        (d.notes || []).map((n) => el('div', { class: 'hint', style: 'color:var(--warn)' }, '⚠ ' + txt(n))),
        (d.applis_ouvertes || []).length ? el('div', { class: 'hint' }, t('cap.open_apps', { apps: d.applis_ouvertes.join(', ') })) : null)), est));
      refresh();
    };
    const detectBtn = E.button(t('cap.detect'), async () => {
      try {
        const r = await E.app().Detect(cap.user);
        if (!r.result) throw new Error(r.error);
        detect = r.result.data;
        cap.items = {};
        for (const id of detect.selection) cap.items[id] = true;
        draw();
      } catch (e) { E.err(e); }
    }, 'primary');
    const destInput = el('input', { type: 'text', value: cap.dest, style: 'flex:1', oninput: (e) => (cap.dest = e.target.value) });
    const runBtn = E.button(t('cap.run'), async () => {
      if (cap.pass.length < 8 || cap.pass !== cap.pass2) { E.err(t('cap.pass_mismatch')); return; }
      runBtn.disabled = true; prog.classList.remove('hidden'); prog.set(1, t('gui.running'));
      try {
        last = await E.app().Capture({ user: cap.user, dest: cap.dest, items: Object.keys(cap.items).filter((k) => cap.items[k]),
          folders: cap.folders.split('\n').map((s) => s.trim()).filter((s) => s), passphrase: cap.pass, teamKey: cap.teamKey, splitGo: Number(cap.splitGo) || 0, includeOneDrive: cap.includeOneDrive });
        cap.pass = cap.pass2 = '';
        if (!last.result) throw new Error(last.error);
        tabs.show('result');
      } catch (e) { E.err(e); } finally { runBtn.disabled = false; }
    }, 'primary');
    E.on('progress', (pct, label) => prog.set(pct, label));
    draw();
    return el('div', null,
      E.panel(t('tab.capture'), el('p', { class: 'muted' }, t('cap.intro')),
        el('div', { class: 'row' }, el('b', null, t('cap.user')), userSelect(cap), detectBtn)),
      list,
      E.panel(null, el('div', { class: 'kv' },
        el('div', { class: 'k' }, t('cap.extra')), el('textarea', { style: 'min-height:50px', oninput: (e) => (cap.folders = e.target.value) }, cap.folders),
        el('div', { class: 'k' }, t('cap.onedrive')), el('input', { type: 'checkbox', checked: cap.includeOneDrive, onchange: (e) => (cap.includeOneDrive = e.target.checked) }),
        el('div', { class: 'k' }, t('cap.dest')), el('div', { class: 'row' }, destInput, E.button(t('gui.browse'), async () => { const d = await E.common().ChooseDir(t('cap.dest')); if (d) { cap.dest = d; destInput.value = d; } })),
        el('div', { class: 'k' }, t('cap.pass')), el('input', { type: 'password', autocomplete: 'off', oninput: (e) => (cap.pass = e.target.value) }),
        el('div', { class: 'k' }, t('cap.pass2')), el('input', { type: 'password', autocomplete: 'off', oninput: (e) => (cap.pass2 = e.target.value) }),
        el('div', { class: 'k' }, t('cap.team')), el('input', { type: 'text', value: cap.teamKey, oninput: (e) => (cap.teamKey = e.target.value.trim()) }),
        el('div', { class: 'k' }, t('cap.split')), el('input', { type: 'number', value: cap.splitGo, oninput: (e) => (cap.splitGo = e.target.value) })),
        el('div', { class: 'row', style: 'margin-top:12px' }, runBtn), prog));
  }

  function restoreTab() {
    const info = el('div', { class: 'small muted' });
    const planBox = el('div');
    const prog = E.progress(); prog.classList.add('hidden');
    const showSummary = () => {
      const s = res.summary;
      E.clear(info);
      if (s) info.append(t('res.summary', { host: s.poste, user: s.utilisateur, date: E.date(s.cree), files: s.fichiers, size: E.size(s.taille_totale) }));
    };
    const archInput = el('input', { type: 'text', value: res.archive, style: 'flex:1', oninput: (e) => (res.archive = e.target.value) });
    const pick = E.button(t('gui.browse'), async () => {
      const f = await E.common().ChooseFile(t('res.archive'), 'Baluchon', '*.baluchon;*.baluchon.001');
      if (!f) return;
      res.archive = f; archInput.value = f;
      try { res.summary = await E.app().Inspect(f); showSummary(); } catch (e) { E.err(e); }
    });
    const req = (apply) => ({ archive: res.archive, passphrase: res.pass, user: res.user, conflict: res.conflict, closeApps: res.closeApps, apply });
    const drawPlan = () => {
      E.clear(planBox);
      if (!res.plan || !res.plan.result) return;
      const d = res.plan.result.data;
      const manual = d.operations.filter((o) => o.statut === 'manuel');
      const conflicts = d.operations.filter((o) => o.conflit).length;
      planBox.append(
        E.panel(t('res.simulate'), el('div', { class: 'note' }, t('res.ops', { n: d.operations.length, c: conflicts })),
          manual.length ? el('div', null, el('h3', null, t('res.manual')), el('ul', null, manual.map((o) => el('li', null, txt(o.detail))))) : null,
          opTable(d.operations), E.resultBar(res.plan.out)),
        E.panel(null, E.confirmBox(t('res.confirm'), t('res.apply'), async () => {
          prog.classList.remove('hidden'); prog.set(1, t('gui.running'));
          try {
            last = await E.app().Restore(req(true));
            res.pass = '';
            if (!last.result) throw new Error(last.error);
            tabs.show('result');
          } catch (e) { E.err(e); }
        })));
    };
    E.on('progress', (pct, label) => prog.set(pct, label));
    drawPlan();
    showSummary();
    return el('div', null,
      E.panel(t('tab.restore'), el('p', { class: 'muted' }, t('res.intro')),
        el('div', { class: 'kv' },
          el('div', { class: 'k' }, t('res.archive')), el('div', null, el('div', { class: 'row' }, archInput, pick), info),
          el('div', { class: 'k' }, t('res.pass')), el('input', { type: 'password', autocomplete: 'off', oninput: (e) => (res.pass = e.target.value) }),
          el('div', { class: 'k' }, t('res.target')), userSelect(res),
          el('div', { class: 'k' }, t('res.conflict')), el('select', { onchange: (e) => (res.conflict = e.target.value) },
            ['rename', 'keep', 'overwrite'].map((v) => el('option', { value: v, selected: res.conflict === v }, t('res.' + v)))),
          el('div', { class: 'k' }, t('res.close_apps')), el('input', { type: 'checkbox', checked: res.closeApps, onchange: (e) => (res.closeApps = e.target.checked) })),
        el('div', { class: 'row', style: 'margin-top:12px' }, E.button(t('res.simulate'), async () => {
          prog.classList.remove('hidden'); prog.set(1, t('gui.running'));
          try { res.plan = await E.app().Restore(req(false)); if (!res.plan.result) throw new Error(res.plan.error); drawPlan(); } catch (e) { E.err(e); }
        }, 'primary')), prog),
      planBox);
  }

  function resultTab() {
    if (!last || !last.result) return E.panel(null, el('p', { class: 'empty' }, t('none')));
    const r = last.result;
    return E.panel(t('tab.result'),
      el('div', { class: 'verdict ' + r.status }, t('status.' + r.status)),
      el('ul', null, r.summary.map((s) => el('li', null, txt(s)))),
      r.data && r.data.operations ? opTable(r.data.operations) : E.findings(r.findings),
      E.resultBar(last.out));
  }

  function build() {
    tabs = E.tabs(E.$('#nav'), E.$('#main'), [
      { id: 'capture', label: () => t('tab.capture'), render: captureTab },
      { id: 'restore', label: () => t('tab.restore'), render: restoreTab },
      { id: 'result', label: () => t('tab.result'), render: resultTab },
    ]);
  }
  E.onLang(() => { const cur = tabs.current(); build(); tabs.show(cur); });
  E.init(async () => { users = await E.app().Users(); build(); }).catch(E.err);
})();
