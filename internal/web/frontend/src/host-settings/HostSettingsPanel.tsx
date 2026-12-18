import {useLayoutEffect, useState} from "react";
import {choices, draftRows, parseDefaults, parseProviders, request, rowOperation, saveBody} from "./model.ts";
import type {DraftRow, LoadedDefaults, ProviderStatus, Target} from "./model.ts";

export interface HostSettingsPanelProps {
  csrf: string;
  enabled: boolean;
  projects: {id: string; name: string}[];
}
type Pending = "load" | "save" | "providers" | null;
interface View {
  target: Target;
  selectedProject: string;
  loaded: LoadedDefaults | null;
  rows: DraftRow[];
  writable: boolean;
  pending: Pending;
  status: string;
  providerStatus: string;
  providers: ProviderStatus[];
}
const initialView = (): View => ({
  target: {scope: "global", project: ""}, selectedProject: "", loaded: null, rows: [], writable: false, pending: null,
  status: "Not loaded. Load reads the host's saved defaults; it starts no agent.", providerStatus: "", providers: [],
});
const sameTarget = (a: Target, b: Target) => a.scope === b.scope && a.project === b.project;
const titles = {provider_model: "Provider and model", thinking: "Thinking", reasoning_summary: "Reasoning summary", text_verbosity: "Reply length"} as const;
const describe = {provider_model: "Which model new workers start with.", thinking: "How much the model reasons before it answers.", reasoning_summary: "Whether a summary of that reasoning is shown.", text_verbosity: "How long replies tend to be."} as const;
const providerStates = {configured: "signed in", expired: "sign-in expired", unavailable: "not signed in"} as const;

function Field({row, locked, update}: {row: DraftRow; locked: boolean; update: (row: DraftRow) => void}) {
  const id = `host-default-${row.name}`;
  const changed = rowOperation(row) !== "unchanged";
  if (row.name === "provider_model") {
    const {explicit, effective, source} = row.saved;
    const state = explicit ? "Set here." : `Default: ${effective.provider} / ${effective.model || "provider default"} (${source}).`;
    return <div className="setting-row host-default-row" data-changed={changed || undefined}>
      <label className="setting-label" htmlFor={id}><span>{titles[row.name]}</span><small className="fine">{`${describe[row.name]} ${state}`}</small></label>
      <div className="setting-control host-default-pair">
        <input id={id} type="text" data-host-edit="" value={row.value.provider} placeholder={effective.provider} maxLength={64} autoComplete="off" spellCheck={false} disabled={locked} aria-label="Provider"
          onChange={event => update({...row, value: {...row.value, provider: event.target.value}})} />
        <input type="text" data-host-edit="" value={row.value.model} placeholder={effective.model || "provider default"} maxLength={256} autoComplete="off" spellCheck={false} disabled={locked} aria-label="Model ID"
          onChange={event => update({...row, value: {...row.value, model: event.target.value}})} />
      </div>
    </div>;
  }
  const {explicit, effective, source} = row.saved;
  return <div className="setting-row host-default-row" data-changed={changed || undefined}>
    <label className="setting-label" htmlFor={id}><span>{titles[row.name]}</span><small className="fine">{`${describe[row.name]} ${explicit ? `Set to ${explicit}.` : `Default: ${effective} (${source}).`}`}</small></label>
    <span className="select-wrap setting-control"><select id={id} data-host-edit="" value={row.value} disabled={locked} onChange={event => update({...row, value: event.target.value})}>
      <option value="">{`Default (${effective})`}</option>
      {choices[row.name].map(value => <option key={value} value={value}>{value}</option>)}
    </select></span>
  </div>;
}

export function HostSettingsPanel({csrf, enabled, projects}: HostSettingsPanelProps) {
  const [view, setView] = useState(initialView);
  // This owner holds lifecycle/admission tokens only; all editable and displayed
  // state belongs to React. Synchronous admission also rejects duplicate events
  // before React commits a disabled control. No DOM queries or manual rendering.
  const [owner] = useState(() => ({live: false, generation: 0, pending: null as AbortController | null,
    target: {scope: "global", project: ""} as Target}));
  const projectsKey = JSON.stringify(projects.map(project => project.id));
  useLayoutEffect(() => {
    owner.live = enabled;
    setView(previous => ({...previous, pending: null, writable: false}));
    return () => {
      owner.live = false;
      owner.generation++;
      const pending = owner.pending;
      owner.pending = null;
      pending?.abort();
    };
  }, [owner, enabled, csrf, projectsKey]);

  const locked = !enabled || view.pending !== null;
  function setTarget(target: Target, selectedProject: string) {
    if (!owner.live || owner.pending) return;
    if (target.project && !projects.some(project => project.id === target.project)) return;
    // A refreshed server list must not strand the user on a removed project.
    if (!projects.some(project => project.id === selectedProject)) selectedProject = "";
    owner.target = target;
    owner.generation++;
    setView(previous => ({...previous, target, selectedProject, loaded: null, rows: [], writable: false,
      status: "Not loaded for this scope."}));
  }
  function updateRow(row: DraftRow) {
    if (!owner.live || owner.pending) return;
    setView(previous => ({...previous, rows: previous.rows.map(current => current.name === row.name ? row : current)}));
  }
  function begin(action: Exclude<Pending, null>, target: Target) {
    if (!owner.live || owner.pending || !sameTarget(target, owner.target)) return null;
    const controller = new AbortController(), generation = ++owner.generation;
    owner.pending = controller;
    setView(previous => ({...previous, pending: action, writable: action === "providers" ? previous.writable : false}));
    const active = () => owner.live && owner.pending === controller && owner.generation === generation && sameTarget(owner.target, target);
    return {signal: controller.signal, active, finish: () => {
      if (!active()) return;
      owner.pending = null;
      setView(previous => ({...previous, pending: null}));
    }};
  }
  function projectAvailable(target: Target) {
    return target.scope === "global" || !!target.project && projects.some(project => project.id === target.project);
  }
  async function load() {
    if (!owner.live || owner.pending) return;
    const target = view.target;
    if (!projectAvailable(target)) {
      setView(previous => ({...previous, status: "Choose a workspace first."})); return;
    }
    const operation = begin("load", target);
    if (!operation) return;
    setView(previous => ({...previous, status: "Loading…"}));
    const query = new URLSearchParams({scope: target.scope});
    if (target.project) query.set("project", target.project);
    try {
      const data = await request(`/settings/host?${query}`, operation.signal, {headers: {Accept: "application/json"}});
      if (!operation.active()) return;
      const loaded = parseDefaults(data, target);
      setView(previous => ({...previous, loaded, rows: draftRows(loaded), writable: true,
        status: "Loaded. Changes apply to workers started later; open conversations keep their own settings."}));
    } catch {
      if (operation.active()) setView(previous => ({...previous,
        status: "Unable to load. Your edits are kept; load again before saving."}));
    } finally { operation.finish(); }
  }
  async function save() {
    if (!owner.live || owner.pending || !view.writable || !view.loaded || !sameTarget(view.target, view.loaded) || !projectAvailable(view.target)) return;
    const target = view.target, body = saveBody(csrf, view.loaded, view.rows);
    if (!body) {
      setView(previous => ({...previous, status: "Nothing changed."})); return;
    }
    const operation = begin("save", target);
    if (!operation) return;
    setView(previous => ({...previous, status: "Saving…"}));
    try {
      const data = await request("/settings/host", operation.signal, {method: "POST", headers: {Accept: "application/json", "Content-Type": "application/x-www-form-urlencoded"}, body});
      if (!operation.active()) return;
      const loaded = parseDefaults(data, target);
      setView(previous => ({...previous, loaded, rows: draftRows(loaded), writable: true,
        status: "Saved for future workers. Running workers are unchanged."}));
    } catch {
      if (operation.active()) setView(previous => ({...previous,
        status: "Save could not be confirmed; it may have completed. Load again and review before retrying."}));
    } finally { operation.finish(); }
  }
  async function loadProviders() {
    const operation = begin("providers", view.target);
    if (!operation) return;
    setView(previous => ({...previous, providerStatus: "Checking…"}));
    try {
      const data = await request("/settings/providers", operation.signal, {headers: {Accept: "application/json"}});
      if (!operation.active()) return;
      const providers = parseProviders(data);
      setView(previous => ({...previous, providers,
        providerStatus: "Checked locally. Nothing was sent to a provider."}));
    } catch {
      if (operation.active()) setView(previous => ({...previous,
        providerStatus: "Status unavailable. Check again to retry."}));
    } finally { operation.finish(); }
  }

  return <>
    <section className="host-settings" data-host-settings="" data-enabled={String(enabled)} aria-busy={view.pending !== null}>
      <h4>Model defaults</h4>
      <p className="fine">What new workers start with. Conversations that are already open keep their own settings.</p>
      <input type="hidden" data-host-csrf="" value={csrf} />
      <div className="setting-row"><div className="setting-label"><span>Apply to</span><small>Everywhere, or one workspace. Load shows what is saved now.</small></div><div className="setting-control host-settings-target">
        <span className="select-wrap"><select data-host-scope="" aria-label="Defaults scope" disabled={locked} value={view.target.scope}
          onChange={event => { const scope = event.target.value; if (scope === "global" || scope === "project") setTarget({scope, project: scope === "project" ? view.selectedProject : ""}, view.selectedProject); }}>
          <option value="global">Everywhere</option><option value="project">One workspace</option>
        </select></span>
        <span className="select-wrap" hidden={view.target.scope !== "project"}><select data-host-project="" aria-label="Workspace" disabled={locked} value={view.selectedProject}
          onChange={event => setTarget({scope: view.target.scope, project: view.target.scope === "project" ? event.target.value : ""}, event.target.value)}>
          <option value="">Choose a workspace</option>
          {projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}
        </select></span>
        <button type="button" className="button" data-host-load="" disabled={locked} onClick={() => { void load(); }}>{view.loaded ? "Reload" : "Load"}</button>
      </div></div>
      <p className="fine" data-host-status="" role="status" aria-live="polite">{view.status}</p>
      <form data-host-form="" hidden={!view.loaded} onSubmit={event => { event.preventDefault(); void save(); }}>
        <div data-host-fields="" className="host-default-rows">{view.rows.map(row => <Field key={row.name} row={row} locked={locked} update={updateRow} />)}</div>
        <div className="host-settings-actions"><button type="submit" className="button primary" data-host-save="" disabled={locked || !view.writable}>Save</button></div>
      </form>
    </section>
    <section className="host-settings" aria-busy={view.pending === "providers"}>
      <h4>Provider sign-in</h4>
      <div className="setting-row"><div className="setting-label"><span>Saved credentials</span><small>Which providers this host is signed in to. To sign in, open a conversation and choose <strong>Accounts &amp; sign-in…</strong> or type <code>/login</code>.</small></div><div className="setting-control">
        <button type="button" className="button" data-host-providers-load="" disabled={locked} onClick={() => { void loadProviders(); }}>Check</button>
      </div></div>
      <p data-host-providers-status="" className="fine" role="status">{view.providerStatus}</p>
      <ul data-host-providers-list="" className="host-provider-list">{view.providers.map(provider => <li key={provider.provider_id}><strong>{provider.provider_id}</strong><span>{`${providerStates[provider.state]}${provider.reason === "anonymous_access" ? " (no credential needed)" : ""} · local check, not network verified`}</span></li>)}</ul>
    </section>
  </>;
}
