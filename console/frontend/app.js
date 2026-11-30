// Console Établi : outils, scénarios, intervention pas à pas, livrables.
(function () {
  const { el, t, txt } = E;
  let tools = [], scenarios = [], profiles = [];
  let iv = null;
  const inputs = { passphrase: '', profile: '', confirm: false, allowNoRP: false };
  const main = () => E.$('#main');
  const sep = (p) => (p.indexOf('\\') >= 0 ? '\\' : '/');
  const stClass = { fait: 'ok', echec: 'fail', a_faire: '', ignore: 'skip' };

  function show(node) { E.clear(main()).append(node); }

  function home() {
    E.clear(E.$('#nav'));
    const toolRows = tools.map((x) => [x.nom, x.present && x.compatible ? x.contrat.version : (x.erreur || t('home.absent')),
      x.present && x.compatible ? E.button(t('home.launch'), () => E.app().Launch(x.nom).catch(E.err)) : '']);
    show(el('div', null,
      E.panel(t('home.tools'), E.table(['', 'Version', ''], toolRows, tools.map((x) => (x.present && x.compatible ? 'ok' : 'fail'))),
        el('div', { class: 'row', style: 'margin-top:8px' }, E.button(t('home.refresh'), async () => { tools = await E.app().Tools(); home(); }))),
      E.panel(t('home.scenarios'), el('div', { class: 'cards' }, scenarios.map((s) => el('div', { class: 'card', style: 'cursor:pointer', onclick: () => newForm(s) },
        el('div', { class: 'v', style: 'font-size:16px' }, txt(s.titre)), el('div', { class: 'k' }, txt(s.description)))))),
      E.panel(null, el('div', { class: 'row' }, E.button(t('home.resume'), async () => {
        const d = await E.common().ChooseDir(t('home.resume_hint'));
        if (!d) return;
        try { iv = await E.app().Open(d); intervention(); } catch (e) { E.err(e); }
      }, 'primary'), el('span', { class: 'muted small' }, t('home.resume_hint'))))));
  }

  async function newForm(s) {
    const f = { scenario: s.id, dir: await E.app().DefaultDir(s.id), technician: '', user: '', ticket: '', symptom: '', profile: '' };
    const dirInput = el('input', { type: 'text', value: f.dir, style: 'flex:1', oninput: (e) => (f.dir = e.target.value) });
    const field = (k, label, area) => [el('div', { class: 'k' }, t(label)), area
      ? el('textarea', { style: 'min-height:70px', oninput: (e) => (f[k] = e.target.value) })
      : el('input', { type: 'text', oninput: (e) => (f[k] = e.target.value) })];
    show(E.panel(t('new.title', { s: txt(s.titre) }), el('p', { class: 'muted' }, txt(s.description)),
      el('div', { class: 'kv' },
        el('div', { class: 'k' }, t('new.dir')), el('div', { class: 'row' }, dirInput, E.button(t('gui.browse'), async () => { const d = await E.common().ChooseDir(t('new.dir')); if (d) { f.dir = d; dirInput.value = d; } })),
        field('technician', 'new.technician'), field('user', 'new.user'), field('ticket', 'new.ticket'), field('symptom', 'new.symptom', true)),
      el('div', { class: 'row', style: 'margin-top:12px' }, E.button(t('iv.back'), home), E.button(t('new.create'), async () => {
        try { iv = await E.app().New(f); intervention(); } catch (e) { E.err(e); }
      }, 'primary'))));
  }

  function stepInputs(st) {
    const box = el('div', { class: 'kv', style: 'margin-top:6px' });
    for (const i of st.saisies || []) {
      if (i === 'passphrase') box.append(el('div', { class: 'k' }, t('iv.passphrase')), el('input', { type: 'password', autocomplete: 'off', oninput: (e) => (inputs.passphrase = e.target.value) }));
      if (i === 'profile') {
        const sel = el('select', { onchange: (e) => (inputs.profile = e.target.value) }, profiles.map((p) => el('option', { value: p.ref, selected: p.ref === (inputs.profile || iv.profil_equerre) }, p.profil + ' (v' + p.version + ')')));
        box.append(el('div', { class: 'k' }, t('iv.profile')), sel);
      }
      if (i === 'confirm') {
        box.append(el('div', { class: 'k' }), el('label', { class: 'chk' }, el('input', { type: 'checkbox', onchange: (e) => (inputs.confirm = e.target.checked) }), t('iv.confirm')));
        if (st.outil === 'purge') box.append(el('div', { class: 'k' }), el('label', { class: 'chk' }, el('input', { type: 'checkbox', onchange: (e) => (inputs.allowNoRP = e.target.checked) }), t('iv.no_rp')));
      }
    }
    return box;
  }

  function intervention() {
    E.clear(E.$('#nav'));
    const next = iv.etapes.find((s) => s.statut === 'a_faire' || s.statut === 'echec');
    const prog = E.progress(); prog.classList.add('hidden');
    E.on('progress', (pct) => prog.set(pct));
    const run = async (st) => {
      prog.classList.remove('hidden'); prog.set(5, t('gui.running'));
      try {
        iv = await E.app().RunStep(dirOf(), st.id, { Passphrase: inputs.passphrase, Profile: inputs.profile, Confirm: inputs.confirm, AllowNoRP: inputs.allowNoRP });
      } catch (e) { E.err(e); iv = await E.app().Open(dirOf()); }
      inputs.passphrase = ''; inputs.confirm = false;
      intervention();
    };
    const stepPanel = (st) => el('div', { class: 'finding ' + (st === next ? 'sev-medium' : 'sev-info') },
      el('div', { class: 'row' },
        el('span', { class: 'badge ' + (stClass[st.statut] === 'ok' ? 'admin' : stClass[st.statut] === 'fail' ? 'user' : '') }, t('st.' + st.statut)),
        el('span', { class: 'title grow' }, txt(st.titre)),
        el('span', { class: 'muted small' }, t('iv.machine.' + st.poste) + (st.poste_execution ? ' — ' + st.poste_execution : '')),
        st.sortie ? E.button(t('iv.report'), () => E.common().OpenPath(dirOf() + sep(dirOf()) + st.sortie + sep(dirOf()) + 'report.html').catch(E.err)) : null),
      (st.resume || []).length ? el('div', { class: 'hint' }, st.resume.map((s) => el('div', null, txt(s)))) : null,
      st.erreur ? el('div', { class: 'hint', style: 'color:var(--fail)' }, st.erreur) : null,
      st === next ? el('div', null, stepInputs(st), el('div', { class: 'row', style: 'margin-top:8px' },
        E.button(st.type === 'manuel' ? t('iv.done') : t('iv.run'), () => run(st), 'primary'),
        E.button(t('iv.skip'), async () => { iv = await E.app().Skip(dirOf(), st.id); intervention(); }))) : null);
    show(el('div', null,
      E.panel(txt(iv.titre) + (iv.ticket ? ' — ' + iv.ticket : ''), el('div', { class: 'small muted' }, dirOf()),
        el('div', { class: 'row', style: 'margin-top:6px' }, E.button(t('iv.back'), home))),
      E.panel(t('iv.steps'), iv.etapes.map(stepPanel), prog),
      E.panel(null, el('div', { class: 'row' }, E.button(t('iv.deliver'), async () => {
        try {
          const f = await E.app().Deliver(dirOf());
          E.toast(t('gui.done'));
          const box = E.$('#deliver'); E.clear(box).append(
            E.button(t('iv.ticket'), () => E.common().OpenPath(f.ticket)), E.button(t('iv.pv'), () => E.common().OpenPath(f.pv)),
            E.button(t('iv.index'), () => E.common().OpenPath(f.index), 'primary'),
            E.button(t('iv.copy_md'), async () => { await E.common().CopyText(await E.common().ReadText(f.ticket_md)); E.toast(t('gui.copied')); }));
        } catch (e) { E.err(e); }
      }, 'primary'), el('div', { id: 'deliver', class: 'row' })))));
  }

  function dirOf() { return iv.dossier; }

  E.onLang(() => (iv ? intervention() : home()));
  E.init(async () => {
    [tools, scenarios] = await Promise.all([E.app().Tools(), E.app().Scenarios()]);
    profiles = (await E.app().Profiles()) || [];
    home();
  }).catch(E.err);
})();
