// Interface d'Équerre.
(function () {
  const { el, t, txt } = E;
  let tabs = null;
  let last = null;
  const state = { profile: '', out: '', h: { technicien: '', utilisateur: '', ticket: '' }, filterGaps: false };
  let catalog = [];
  const stClass = { pass: 'ok', warn: 'warn', fail: 'fail', error: 'fail', skip: 'skip', info: 'info' };

  function input(obj, key, attrs) {
    return el('input', Object.assign({ type: 'text', value: obj[key] || '', oninput: (e) => (obj[key] = e.target.value) }, attrs || {}));
  }

  function handoverForm() {
    return el('div', { class: 'kv' },
      el('div', { class: 'k' }, t('check.technician')), input(state.h, 'technicien'),
      el('div', { class: 'k' }, t('check.user')), input(state.h, 'utilisateur'),
      el('div', { class: 'k' }, t('check.ticket')), input(state.h, 'ticket'));
  }

  function checkTab() {
    const sel = el('select', { style: 'min-width:420px' });
    const info = el('div', { class: 'small muted' });
    const prog = E.progress(); prog.classList.add('hidden');
    const showInfo = async () => {
      E.clear(info);
      if (!state.profile) return;
      try {
        const r = await E.app().Resolved(state.profile);
        info.append(t('check.controls', { n: r.profil.controles.length }), ' — ', t('check.signature', { s: r.profil.signature }));
        if (r.problemes && r.problemes.length) info.append(el('div', { class: 'note fail' }, t('check.problems') + ' : ' + r.problemes.join(' ; ')));
      } catch (e) { info.append(el('div', { class: 'note fail' }, String(e))); }
    };
    E.app().Profiles().then((list) => {
      for (const p of list) sel.append(el('option', { value: p.ref, selected: p.ref === state.profile }, p.profil + ' (v' + p.version + ')' + (p.embarque ? ' — ' + t('check.builtin') : '')));
      if (!state.profile && list.length) state.profile = list[0].ref;
      sel.value = state.profile;
      showInfo();
    });
    sel.addEventListener('change', () => { state.profile = sel.value; showInfo(); });
    const other = E.button(t('check.file'), async () => {
      const f = await E.common().ChooseFile(t('check.profile'), 'YAML', '*.yaml;*.yml');
      if (f) { state.profile = f; sel.append(el('option', { value: f, selected: true }, f)); sel.value = f; showInfo(); }
    });
    const btn = E.button(t('check.start'), () => run(''), 'primary');
    async function run(retry) {
      btn.disabled = true; prog.classList.remove('hidden'); prog.set(0, t('gui.running'));
      try {
        if (!state.out || retry) state.out = await E.common().DefaultOut();
        last = await E.app().Check(state.out, state.profile, retry, state.h);
        if (!last.result) throw new Error(last.error);
        tabs.show('results');
      } catch (e) { E.err(e); } finally { btn.disabled = false; }
    }
    checkTab.run = run;
    E.on('progress', (pct, label) => prog.set(pct, label));
    return el('div', null,
      E.panel(t('tab.check'), el('p', { class: 'muted' }, t('check.intro')),
        el('h3', null, t('check.profile')), el('div', { class: 'row' }, sel, other), info,
        el('h3', null, t('check.handover')), handoverForm(),
        el('div', { class: 'row', style: 'margin-top:12px' }, btn), prog));
  }

  function resultsTab() {
    if (!last || !last.result) return E.panel(null, el('p', { class: 'empty' }, t('results.none')));
    const r = last.result, d = r.data;
    const rows = d.controles.filter((c) => !state.filterGaps || (c.statut !== 'pass' && c.statut !== 'skip'));
    const table = E.table([t('col.status'), t('col.family'), t('col.check'), t('col.severity'), t('col.expected'), t('col.found'), t('col.fix')],
      rows.map((c) => [t('st.' + c.statut), c.famille, c.nom, c.gravite, c.attendu, c.constate, c.statut === 'pass' ? '' : (txt(c.correction) || txt(c.preuve))]),
      rows.map((c) => stClass[c.statut]));
    const gaps = d.controles.some((c) => c.statut !== 'pass' && c.statut !== 'skip');
    return el('div', null,
      E.panel(d.profil.nom + ' v' + d.profil.version,
        el('div', { class: 'verdict ' + r.status }, txt(d.verdict_texte)),
        el('ul', null, r.summary.map((s) => el('li', null, txt(s)))),
        el('div', { class: 'row' },
          gaps ? E.button(t('results.retry'), () => { tabs.show('check'); checkTab.run(last.out + (last.out.indexOf('\\') >= 0 ? '\\' : '/') + 'result.json'); }, 'primary') : null,
          el('label', { class: 'chk' }, el('input', { type: 'checkbox', checked: state.filterGaps, onchange: (e) => { state.filterGaps = e.target.checked; tabs.show('results'); } }), t('results.filter_gaps'))),
        E.resultBar(last.out)),
      E.panel(t('tab.results'), table));
  }

  function pvTab() {
    if (!last || !last.result) return E.panel(null, el('p', { class: 'empty' }, t('results.none')));
    return E.panel(t('tab.pv'), el('p', { class: 'muted' }, t('pv.intro')), handoverForm(),
      el('div', { class: 'row', style: 'margin-top:12px' }, E.button(t('pv.generate'), async () => {
        try {
          const from = last.out + (last.out.indexOf('\\') >= 0 ? '\\' : '/') + 'result.json';
          const out = await E.common().DefaultOut();
          const r = await E.app().PV(out, from, state.h);
          if (!r.result) throw new Error(r.error);
          await E.common().OpenPath(out + (out.indexOf('\\') >= 0 ? '\\' : '/') + 'report.html');
        } catch (e) { E.err(e); }
      }, 'primary')));
  }

  // --- Éditeur de profils ------------------------------------------------
  let draft = { profil: '', version: 1, client: '', herite: '', controles: [] };

  function paramInput(ctl, pd) {
    const v = ctl.params[pd.name];
    const set = (x) => { if (x === '' || x === null || (Array.isArray(x) && !x.length)) delete ctl.params[pd.name]; else ctl.params[pd.name] = x; refreshPreview(); };
    switch (pd.kind) {
      case 'bool': return el('input', { type: 'checkbox', checked: v === true, onchange: (e) => set(e.target.checked) });
      case 'int': return el('input', { type: 'number', value: v === undefined ? '' : v, oninput: (e) => set(e.target.value === '' ? '' : Number(e.target.value)) });
      case 'choice': return el('select', { onchange: (e) => set(e.target.value) }, el('option', { value: '' }, '—'), pd.choices.map((c) => el('option', { value: c, selected: c === v }, c)));
      case 'list':
        if (Array.isArray(v) && v.some((x) => typeof x === 'object')) return el('code', null, JSON.stringify(v));
        return el('textarea', { style: 'min-height:50px', oninput: (e) => set(e.target.value.split('\n').map((s) => s.trim()).filter((s) => s)) }, Array.isArray(v) ? v.join('\n') : (v || ''));
      default: return el('input', { type: 'text', value: v === undefined ? '' : (typeof v === 'object' ? JSON.stringify(v) : v), oninput: (e) => set(e.target.value) });
    }
  }

  let preview = null;
  async function refreshPreview() {
    if (!preview) return;
    try { preview.value = await E.app().ProfileYAML(draft); } catch (e) { preview.value = String(e); }
  }

  function controlBox(ctl, i, redraw) {
    const def = catalog.find((c) => c.id === ctl.id) || { params: [], title: { fr: ctl.id, en: ctl.id } };
    const known = def.params.map((p) => p.name);
    const others = Object.keys(ctl.params || {}).filter((k) => known.indexOf(k) < 0);
    return el('div', { class: 'panel' },
      el('div', { class: 'row' }, el('b', null, ctl.id), el('span', { class: 'muted grow' }, txt(def.title)),
        E.button(t('editor.remove'), () => { draft.controles.splice(i, 1); redraw(); })),
      el('div', { class: 'kv', style: 'margin-top:6px' },
        el('div', { class: 'k' }, t('editor.label')), input(ctl, 'nom', { oninput: (e) => { ctl.nom = e.target.value; refreshPreview(); } }),
        el('div', { class: 'k' }, t('col.severity')), el('select', { onchange: (e) => { ctl.gravite = e.target.value; refreshPreview(); } },
          ['bloquant', 'avertissement', 'info'].map((g) => el('option', { value: g, selected: ctl.gravite === g }, g))),
        el('div', { class: 'k' }, t('editor.disabled')), el('input', { type: 'checkbox', checked: !!ctl.desactive, onchange: (e) => { ctl.desactive = e.target.checked; refreshPreview(); } }),
        def.params.map((pd) => [el('div', { class: 'k' }, pd.name + (pd.required ? ' *' : ''), el('div', { class: 'small' }, txt(pd.desc))), paramInput(ctl, pd)]).flat(),
        others.length ? [el('div', { class: 'k' }, t('editor.other')), el('code', null, JSON.stringify(others.reduce((o, k) => { o[k] = ctl.params[k]; return o; }, {})))] : []));
  }

  function editorTab() {
    const root = el('div');
    const redraw = () => {
      E.clear(root);
      const add = el('select', null, el('option', { value: '' }, t('editor.add') + '…'), catalog.map((c) => el('option', { value: c.id }, c.id + ' — ' + txt(c.title))));
      add.addEventListener('change', () => { if (add.value) { draft.controles.push({ id: add.value, nom: '', gravite: 'avertissement', params: {} }); redraw(); } });
      preview = el('textarea', { readonly: true, style: 'min-height:260px' });
      root.append(
        E.panel(t('tab.editor'), el('p', { class: 'muted' }, t('editor.intro')),
          el('div', { class: 'row' },
            E.button(t('editor.new'), () => { draft = { profil: '', version: 1, client: '', herite: 'base-entreprise.yaml', controles: [] }; redraw(); }),
            E.button(t('editor.open'), async () => {
              const f = await E.common().ChooseFile(t('editor.open'), 'YAML', '*.yaml;*.yml');
              if (!f) return;
              try { draft = await E.app().OpenProfile(f); draft.controles = (draft.controles || []).map((c) => Object.assign({ params: {} }, c)); redraw(); } catch (e) { E.err(e); }
            }),
            E.button(t('editor.save'), async () => {
              const f = await E.common().ChooseSave(t('editor.save'), (draft.profil || 'profil').replace(/[^\w-]+/g, '-') + '.yaml', '*.yaml');
              if (!f) return;
              try { await E.app().SaveProfile(f, draft); E.toast(t('editor.saved')); } catch (e) { E.err(e); }
            }, 'primary')),
          el('div', { class: 'kv', style: 'margin-top:10px' },
            el('div', { class: 'k' }, t('editor.name')), input(draft, 'profil', { oninput: (e) => { draft.profil = e.target.value; refreshPreview(); } }),
            el('div', { class: 'k' }, t('editor.version')), el('input', { type: 'number', value: draft.version, oninput: (e) => { draft.version = Number(e.target.value); refreshPreview(); } }),
            el('div', { class: 'k' }, t('editor.client')), input(draft, 'client', { oninput: (e) => { draft.client = e.target.value; refreshPreview(); } }),
            el('div', { class: 'k' }, t('editor.inherits')), input(draft, 'herite', { oninput: (e) => { draft.herite = e.target.value; refreshPreview(); } })),
          el('div', { style: 'margin-top:10px' }, add)),
        el('div', null, draft.controles.map((c, i) => controlBox(c, i, redraw))),
        E.panel(t('editor.preview'), preview));
      refreshPreview();
    };
    redraw();
    return root;
  }

  function build() {
    tabs = E.tabs(E.$('#nav'), E.$('#main'), [
      { id: 'check', label: () => t('tab.check'), render: checkTab },
      { id: 'results', label: () => t('tab.results'), render: resultsTab },
      { id: 'pv', label: () => t('tab.pv'), render: pvTab },
      { id: 'editor', label: () => t('tab.editor'), render: editorTab },
    ]);
  }

  E.onLang(() => { const cur = tabs.current(); build(); tabs.show(cur); });
  E.init(async () => { catalog = await E.app().Catalog(); build(); }).catch(E.err);
})();
