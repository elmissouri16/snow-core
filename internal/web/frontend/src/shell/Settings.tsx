import {useLayoutEffect, useRef} from 'react';
import type {ReactNode} from 'react';
import {HostSettingsPanel} from '../host-settings/HostSettingsPanel';
import {BrowserInventory} from '../browser-access/BrowserInventory';
import type {ShellController, ViewState} from './controller';
import type {Navigate, ShellBootstrap} from './model';
import {projectURL} from './model';
import {NavigationLink} from './Sidebar';
import {Icon} from './Icons';
const CSRF = ({value}: {value: string}) => <input type="hidden" name="csrf" value={value} />;
const sections = [
  {id: 'general', label: 'General', icon: 'settings'},
  {id: 'workspaces', label: 'Workspaces', icon: 'folder'},
  {id: 'access', label: 'Browser access', icon: 'panel'},
] as const;
/** One setting: a name, one line saying what it does, and its control. */
export function SettingRow({name, hint, children, htmlFor}: {name: ReactNode; hint?: ReactNode; children: ReactNode; htmlFor?: string}) {
  const Label = htmlFor ? 'label' : 'div';
  return <div className="setting-row"><Label className="setting-label" htmlFor={htmlFor}><span>{name}</span>{hint && <small>{hint}</small>}</Label><div className="setting-control">{children}</div></div>;
}
export function BrowserAccess({data}: {data: ShellBootstrap}) {
  return <>
    <BrowserInventory csrf={data.csrf} />
    <h4>Pair another device</h4>
    <div className="settings-rows">
      <SettingRow name="Pairing code" hint={`Generate a code, then open this Snow's address on the other device and enter it. Generating a code replaces the previous one; browsers already paired stay signed in.`}>
        <form method="post" action="/access/pair"><CSRF value={data.csrf} /><button className="button" type="submit">Generate code</button></form>
      </SettingRow>
      {data.pairingCode && <div className="pairing-result" role="status"><label htmlFor="pairing-code">Pairing code · valid for 30 days · treat it like a password</label><input id="pairing-code" type="text" value={data.pairingCode} readOnly autoComplete="off" spellCheck={false} /></div>}
    </div>
    <h4>Sign out</h4>
    <div className="settings-rows">
      <SettingRow name="This browser" hint="Removes this browser's access. Others stay signed in.">
        <form method="post" action="/logout"><CSRF value={data.csrf} /><button className="button" type="submit">Sign out</button></form>
      </SettingRow>
      <SettingRow name="All browsers" hint="Every browser must pair again. The new code is printed where Snow is running.">
        <form method="post" action="/access/revoke-all" className="settings-inline"><CSRF value={data.csrf} /><label className="checkbox-label"><input type="checkbox" name="confirm" value="revoke" required /> I'm sure</label><button className="button danger" type="submit">Sign out all</button></form>
      </SettingRow>
    </div>
  </>;
}
function WorkspaceRow({project, csrf, navigate, c}: {project: ShellBootstrap['projects'][number]; csrf: string; navigate: Navigate; c: ShellController}) {
  return <div className="setting-row settings-workspace-row">
    <NavigationLink className="setting-label" href={projectURL(project.id)} navigate={navigate}><span><Icon name="folder" />{project.name}</span><small>{project.available ? project.path : `${project.path} · folder unavailable`}</small></NavigationLink>
    <div className="setting-control">
      <form method="post" action={`/projects/${encodeURIComponent(project.id)}/skills`}><CSRF value={csrf} /><input type="hidden" name="enable_skills" value={project.skillsEnabled ? '' : 'runtime'} /><button type="submit" className="button quiet toggle" aria-pressed={project.skillsEnabled} aria-label={`${project.skillsEnabled ? 'Disable' : 'Enable'} installed skills for ${project.name}`} title="Whether installed skills load on the next start" disabled={!project.available}>Skills {project.skillsEnabled ? 'on' : 'off'}</button></form>
      {project.trustRemembered && <form method="post" action={`/projects/${encodeURIComponent(project.id)}/trust/revoke`} data-project-trust-revoke=""><CSRF value={csrf} /><input type="hidden" name="confirm" value="revoke" /><button type="submit" className="button quiet" aria-label={`Forget trust for ${project.name}`} title="Ask for confirmation again before the next start">Forget trust</button></form>}
      <button type="button" className="quiet icon-button settings-workspace-remove" data-settings-workspace-remove={project.id} aria-label={`Remove ${project.name}`} title="Remove from this manager" onClick={event => c.openRemoval({project: project.id, trigger: event.currentTarget})}><Icon name="close" /></button>
    </div>
  </div>;
}
export function Settings({controller: c, view}: {controller: ShellController; view: ViewState}) {
  const dialog = useRef<HTMLDialogElement>(null), options = useRef<HTMLDivElement>(null), close = useRef<HTMLButtonElement>(null);
  const data = view.bootstrap;
  useLayoutEffect(() => {
    const node = dialog.current;
    if (!node) return;
    if (view.settings && !node.open) { node.returnValue = ''; node.showModal(); close.current?.focus(); }
    else if (!view.settings && node.open) node.close();
  }, [!!view.settings]);
  useLayoutEffect(() => { if (options.current) options.current.scrollTop = 0; }, [view.settings]);
  useLayoutEffect(() => () => { if (dialog.current?.open) dialog.current.close(); }, []);
  if (!data) return null;
  const navigate = (href: string, source?: HTMLElement) => { c.closeSettings(); c.navigation(false); return c.navigate(href, source); };
  return <dialog ref={dialog} id="settings-dialog" className="settings-dialog" aria-labelledby="settings-title"
    onCancel={event => { event.preventDefault(); c.closeSettings(); }}
    onClick={event => { if (event.target !== event.currentTarget) return; const rect = event.currentTarget.getBoundingClientRect(); if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) c.closeSettings(); }}>
    <div className="settings-layout">
      <nav className="settings-nav" aria-label="Settings sections"><h2 id="settings-title">Settings</h2><div className="settings-nav-list">
        {sections.map(section => <button key={section.id} type="button" data-settings-section={section.id} aria-controls={`settings-${section.id}`} aria-current={view.settings === section.id ? 'true' : undefined}
          onClick={event => { event.stopPropagation(); c.publish({settings: section.id}); }}><Icon name={section.icon} /><span>{section.label}</span></button>)}
      </div></nav>
      <div className="settings-column"><header className="settings-header"><button ref={close} type="button" className="settings-close" data-settings-close="" aria-label="Close Settings" autoFocus onClick={event => { event.stopPropagation(); c.closeSettings(); }}><Icon name="close" /></button></header>
        <div className="settings-options" ref={options}>
          <section id="settings-general" data-settings-panel="general" aria-labelledby="settings-general-title" hidden={view.settings !== 'general'}>
            <h3 id="settings-general-title" className="settings-section-title">General</h3>
            <div className="settings-rows">
              <SettingRow name="Theme" hint="Saved in this browser only.">
                <div className="segmented" role="group" aria-label="Theme">
                  {(['light', 'dark'] as const).map(theme => <button key={theme} type="button" data-theme-choice={theme} aria-pressed={view.theme === theme} onClick={event => { event.stopPropagation(); c.theme(theme); }}><Icon name={theme} />{theme === 'light' ? 'Light' : 'Dark'}</button>)}
                </div>
              </SettingRow>
            </div>
            <HostSettingsPanel csrf={data.csrf} enabled={data.hostSettingsEnabled} projects={data.projects.map(({id, name}) => ({id, name}))} />
            <div className="settings-host"><span className="status-dot" />Snow {data.version}<a className="version" href="/static/HARNESS-NOTICE.txt">Third-party notices</a></div>
          </section>
          <section id="settings-workspaces" data-settings-panel="workspaces" aria-labelledby="settings-workspaces-title" hidden={view.settings !== 'workspaces'}>
            <h3 id="settings-workspaces-title" className="settings-section-title">Workspaces</h3>
            <nav className="settings-rows settings-workspace-list" aria-label="Registered workspaces">
              {data.projects.map(project => <WorkspaceRow key={project.id} project={project} csrf={data.csrf} navigate={navigate} c={c} />)}
              {!data.projects.length && <p className="fine">No workspaces yet.</p>}
            </nav>
            <div className="settings-actions"><NavigationLink className="button" href="/?view=projects#add-project" navigate={navigate}><Icon name="plus" />Add workspace</NavigationLink></div>
            <p className="fine"><strong>Skills</strong>: whether the workspace's installed skills load on its next start. <strong>Forget trust</strong>: ask for confirmation again before the next start. Neither touches a running agent.</p>
            <h4>Projects folder</h4>
            <div className="settings-rows">
              <SettingRow name="Location" hint="Workspaces added by name are created here on the Snow host. Empty means ~/snow-projects." htmlFor="settings-projects-dir">
                <form method="post" action="/settings/projects-dir" className="settings-projects-dir"><input type="hidden" name="csrf" value={data.csrf} /><input id="settings-projects-dir" name="path" defaultValue={data.projectsDir} maxLength={4096} autoComplete="off" spellCheck={false} placeholder="~/snow-projects" /><button type="button" className="button" data-folder-open="" data-folder-target="#settings-projects-dir" aria-label="Browse host folders">Browse</button><button type="submit" className="button">Save</button></form>
              </SettingRow>
            </div>
          </section>
          <section id="settings-access" data-settings-panel="access" aria-labelledby="settings-access-title" hidden={view.settings !== 'access'}>
            <h3 id="settings-access-title" className="settings-section-title">Browser access</h3>
            {data.view === 'access' ? <><p>Browser access controls are open in the workspace behind Settings.</p><button className="button" type="button" data-settings-close="" data-settings-access-return="" onClick={event => { event.stopPropagation(); c.publish({settingsReturn: document.getElementById('workspace-content')}); c.closeSettings(); }}>Show browser access controls</button></> : <BrowserAccess data={data} />}
          </section>
        </div>
      </div>
    </div>
  </dialog>;
}
